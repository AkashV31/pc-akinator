package system

import (
	"net"
	"os"
	"strconv"
	"testing"
)

func TestSocketOwnerIsKnown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	uid, found := socketOwner(c.LocalAddr().(*net.TCPAddr).Port)
	if !found || uid != strconv.Itoa(os.Geteuid()) {
		t.Errorf("owner %q, found %v", uid, found)
	}
	if _, found := socketOwner(1); found {
		t.Error("found an owner for a port that is not in use")
	}
	if _, found := ownerIn([]byte{255, 255, 255, 255, 1}, 1); found {
		t.Error("accepted a broken list")
	}
}

func TestCloudFilesAreNotDownloaded(t *testing.T) {
	Harden()
	if v, err := cloudPolicy(policyGet, 0); err != nil || v != policyOff {
		t.Errorf("policy %d, %v", v, err)
	}
}
