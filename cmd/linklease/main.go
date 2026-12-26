// Copyright Haldra 2026
// SPDX-License-Identifier: Apache-2.0

// Command linklease manages time-limited network access on Linux.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/haldras/linklease"
)

const usage = `Usage:
  linklease attach IFACE --ttl DURATION [--name LEASE]
  linklease join LEASE IFACE
  linklease renew LEASE --ttl DURATION
  linklease status LEASE [--json]
  linklease revoke LEASE
  linklease detach LEASE

The lease name defaults to IFACE. Use durations such as 30s or 5m.
Revoke blocks traffic. Detach removes the filters and allows traffic again.
`

var version = "devel"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type command struct {
	op    string
	lease linklease.Lease
	iface string
	ttl   time.Duration
	json  bool
}

func parse(args []string) (command, error) {
	var c command
	if len(args) < 2 {
		return c, fmt.Errorf("expected a command and a lease or interface")
	}
	c.op = args[0]
	name := args[1]
	fs := flag.NewFlagSet(c.op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	switch c.op {
	case "attach":
		c.iface = name
		fs.StringVar(&name, "name", name, "lease name")
		fs.DurationVar(&c.ttl, "ttl", 0, "lease duration")
	case "renew":
		fs.DurationVar(&c.ttl, "ttl", 0, "lease duration")
	case "join":
		if len(args) != 3 {
			return c, fmt.Errorf("join requires a lease and an interface")
		}
		c.iface = args[2]
		args = args[:2]
	case "status":
		fs.BoolVar(&c.json, "json", false, "print JSON")
	case "revoke", "detach":
	default:
		return c, fmt.Errorf("unknown command %q", c.op)
	}
	if err := fs.Parse(args[2:]); err != nil {
		return c, err
	}
	if fs.NArg() != 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if (c.op == "attach" || c.op == "renew") && c.ttl <= 0 {
		return c, linklease.ErrTTL
	}
	c.lease = linklease.Lease(name)
	return c, nil
}

func (c command) execute(out io.Writer) error {
	switch c.op {
	case "attach":
		return c.lease.Attach(c.iface, c.ttl)
	case "join":
		return c.lease.Join(c.iface)
	case "renew":
		return c.lease.Renew(c.ttl)
	case "revoke":
		return c.lease.Revoke()
	case "detach":
		return c.lease.Detach()
	default:
		s, err := c.lease.Status()
		if err != nil {
			return err
		}
		return c.writeStatus(out, s)
	}
}

func (c command) writeStatus(out io.Writer, s linklease.Status) error {
	if c.json {
		return json.NewEncoder(out).Encode(struct {
			Lease     linklease.Lease `json:"lease"`
			State     string          `json:"state"`
			Remaining time.Duration   `json:"remaining_ns"`
			Dropped   uint64          `json:"dropped"`
		}{c.lease, s.State, s.Remaining, s.Dropped})
	}
	_, err := fmt.Fprintf(out, "%s %s  remaining %s  dropped %d\n", c.lease, s.State, s.Remaining, s.Dropped)
	return err
}

func run(args []string, out, stderr io.Writer) int {
	if len(args) == 1 {
		switch args[0] {
		case "--help", "-h", "help":
			_, _ = fmt.Fprint(out, usage)
			return 0
		case "--version":
			_, _ = fmt.Fprintln(out, version)
			return 0
		}
	}
	c, err := parse(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "linklease: %v\n\n%s", err, usage)
		return 2
	}
	if err := c.execute(out); err != nil {
		_, _ = fmt.Fprintf(stderr, "linklease: %v\n", err)
		return 1
	}
	return 0
}
