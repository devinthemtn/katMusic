package cast

import (
	"context"
	"net"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// Device is a Cast receiver found on the LAN. Speaker groups made in the
// Google Home app are devices too, so casting to one plays in several rooms.
type Device struct {
	ID    string `json:"id"`
	Name  string `json:"name"`  // "Kitchen speaker"
	Model string `json:"model"` // "Google Nest Mini", "Google Cast Group"
	Host  string `json:"host"`
	Port  int    `json:"port"`
}

// Group reports whether d is a speaker group.
func (d Device) Group() bool { return d.Model == "Google Cast Group" }

const castService = "_googlecast._tcp.local."

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Discover looks for Cast devices for up to wait and returns those that
// answered, sorted by name.
//
// It sends one-shot mDNS queries from an ordinary UDP port, so devices answer
// it directly (RFC 6762 §6.7) and nothing needs port 5353, which the OS's
// own mDNS service usually holds.
func Discover(ctx context.Context, wait time.Duration) ([]Device, error) {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer pc.Close()
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	go func() {
		<-ctx.Done()
		pc.SetReadDeadline(time.Now()) // unblock the reader
	}()

	r := newRecords()
	ifaces := multicastInterfaces()
	go func() { // ask again now and then: mDNS is UDP, packets get lost
		t := time.NewTicker(700 * time.Millisecond)
		defer t.Stop()
		for {
			sendQueries(pc, ifaces, r.queries())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	buf := make([]byte, 9000)
	for {
		n, _, err := pc.ReadFromUDP(buf)
		if err != nil {
			break // the deadline, at the end of the wait
		}
		r.add(buf[:n])
	}
	return r.devices(), nil
}

// multicastInterfaces lists the interfaces to query on: up, multicast, with
// an IPv4 address, not loopback.
func multicastInterfaces() []net.Interface {
	all, _ := net.Interfaces()
	var out []net.Interface
	for _, ifi := range all {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ifi)
				break
			}
		}
	}
	return out
}

func sendQueries(pc *net.UDPConn, ifaces []net.Interface, packets [][]byte) {
	p := ipv4.NewPacketConn(pc)
	p.SetMulticastTTL(255)
	for _, pkt := range packets {
		if len(ifaces) == 0 {
			pc.WriteToUDP(pkt, mdnsGroup)
			continue
		}
		for i := range ifaces {
			if p.SetMulticastInterface(&ifaces[i]) == nil {
				pc.WriteToUDP(pkt, mdnsGroup)
			}
		}
	}
}

// query builds an mDNS question packet.
func query(qs ...dnsmessage.Question) []byte {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{})
	b.EnableCompression()
	b.StartQuestions()
	for _, q := range qs {
		b.Question(q)
	}
	out, _ := b.Finish()
	return out
}

// classINUnicast is class IN with the "unicast response" bit set.
const classINUnicast = dnsmessage.ClassINET | 1<<15

// records collects answers from all devices. Not safe for concurrent use
// except queries, which the sender goroutine calls.
type records struct {
	ptr   map[string]bool // instance names
	srv   map[string]dnsmessage.SRVResource
	txt   map[string][]string
	addrs map[string]net.IP // host name → address
	want  chan []string     // instances lacking SRV/TXT, for follow-up queries
}

func newRecords() *records {
	return &records{
		ptr:   map[string]bool{},
		srv:   map[string]dnsmessage.SRVResource{},
		txt:   map[string][]string{},
		addrs: map[string]net.IP{},
		want:  make(chan []string, 1),
	}
}

// queries returns the packets to send: the service question, plus SRV and
// TXT questions for devices that answered only in part.
func (r *records) queries() [][]byte {
	pkts := [][]byte{query(dnsmessage.Question{
		Name: dnsmessage.MustNewName(castService), Type: dnsmessage.TypePTR, Class: classINUnicast,
	})}
	select {
	case missing := <-r.want:
		for _, inst := range missing {
			n, err := dnsmessage.NewName(inst)
			if err != nil {
				continue
			}
			pkts = append(pkts, query(
				dnsmessage.Question{Name: n, Type: dnsmessage.TypeSRV, Class: classINUnicast},
				dnsmessage.Question{Name: n, Type: dnsmessage.TypeTXT, Class: classINUnicast},
			))
		}
	default:
	}
	return pkts
}

// add records the resources in one response packet.
func (r *records) add(pkt []byte) {
	var p dnsmessage.Parser
	h, err := p.Start(pkt)
	if err != nil || !h.Response {
		return
	}
	if p.SkipAllQuestions() != nil {
		return
	}
	var rrs []dnsmessage.Resource
	if a, err := p.AllAnswers(); err == nil {
		rrs = append(rrs, a...)
	}
	if a, err := p.AllAuthorities(); err == nil {
		rrs = append(rrs, a...)
	}
	if a, err := p.AllAdditionals(); err == nil {
		rrs = append(rrs, a...)
	}
	for _, rr := range rrs {
		name := strings.ToLower(rr.Header.Name.String())
		switch b := rr.Body.(type) {
		case *dnsmessage.PTRResource:
			if name == castService {
				r.ptr[strings.ToLower(b.PTR.String())] = true
			}
		case *dnsmessage.SRVResource:
			r.srv[name] = *b
		case *dnsmessage.TXTResource:
			r.txt[name] = b.TXT
		case *dnsmessage.AResource:
			r.addrs[name] = net.IP(b.A[:])
		}
	}
	var missing []string
	for inst := range r.ptr {
		if _, ok := r.srv[inst]; !ok {
			missing = append(missing, inst)
		} else if _, ok := r.txt[inst]; !ok {
			missing = append(missing, inst)
		}
	}
	if len(missing) > 0 {
		select {
		case r.want <- missing:
		default:
		}
	}
}

// devices returns the complete devices found, by name.
func (r *records) devices() []Device {
	seen := map[string]bool{}
	var out []Device
	for inst := range r.ptr {
		srv, ok := r.srv[inst]
		if !ok {
			continue
		}
		ip := r.addrs[strings.ToLower(srv.Target.String())]
		if ip == nil {
			continue
		}
		d := Device{Host: ip.String(), Port: int(srv.Port)}
		for _, kv := range r.txt[inst] {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "id":
				d.ID = v
			case "fn":
				d.Name = v
			case "md":
				d.Model = v
			}
		}
		if d.ID == "" {
			d.ID = inst
		}
		if d.Name == "" {
			d.Name, _, _ = strings.Cut(inst, ".")
		}
		if seen[d.ID] {
			continue
		}
		seen[d.ID] = true
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
