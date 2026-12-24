package secure

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestHandshakeAndEncryptedMessages(t *testing.T) {
	admin, err := IdentityFromEd25519Seed(strings.Repeat("11", 32))
	if err != nil {
		t.Fatal(err)
	}
	node, err := IdentityFromEd25519Seed(strings.Repeat("22", 32))
	if err != nil {
		t.Fatal(err)
	}

	// Node initiates to panel (admin).
	initFrame, pending, err := StartHandshake(node, admin.EdPubHex, 1000)
	if err != nil {
		t.Fatal(err)
	}
	respFrame, panelSession, err := AcceptHandshake(admin, initFrame, 1001)
	if err != nil {
		t.Fatal(err)
	}
	nodeSession, err := FinishHandshake(node, pending, respFrame)
	if err != nil {
		t.Fatal(err)
	}
	if nodeSession.SID != panelSession.SID {
		t.Fatalf("sid mismatch %q != %q", nodeSession.SID, panelSession.SID)
	}

	// Node -> panel payload.
	plain := []byte(`{"kind":"state_tip","node_id":"abc"}`)
	data, err := nodeSession.Encrypt("yantr/state-tip", plain)
	if err != nil {
		t.Fatal(err)
	}
	if data["kind"] != "msg" || data["sid"] != nodeSession.SID {
		t.Fatalf("unexpected wrapper: %#v", data)
	}
	got, err := panelSession.Decrypt("yantr/state-tip", data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("plaintext = %q", got)
	}
	// Replay must fail.
	if _, err := panelSession.Decrypt("yantr/state-tip", data); err == nil {
		t.Fatal("replayed message accepted")
	}
	// Wrong collection in AAD must fail.
	data2, err := nodeSession.Encrypt("yantr/state-tip", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := panelSession.Decrypt("yantr/cmd", data2); err == nil {
		t.Fatal("collection AAD mismatch accepted")
	}

	// Panel -> node direction after committing first node message.
	respData, err := panelSession.Encrypt("yantr/cmd", []byte("cmd"))
	if err != nil {
		t.Fatal(err)
	}
	gotCmd, err := nodeSession.Decrypt("yantr/cmd", respData)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCmd) != "cmd" {
		t.Fatalf("cmd = %q", gotCmd)
	}

	// Tampered confirmation should fail finish.
	_, pending2, err := StartHandshake(admin, node.EdPubHex, 2000)
	if err != nil {
		t.Fatal(err)
	}
	init2 := pending2.Frame
	resp2, _, err := AcceptHandshake(node, init2, 2001)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Confirm = "AAAA"
	if _, err := FinishHandshake(admin, pending2, resp2); err == nil {
		t.Fatal("bad confirmation accepted")
	}

	// Session expiry check.
	now := time.Unix(5000, 0)
	if !nodeSession.Expired(now, time.Hour) {
		t.Fatal("session should expire")
	}
}
