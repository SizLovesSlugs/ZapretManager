package selfupdate

import (
	"testing"

	"zapret-manager/internal/version"
)

func TestRemoteOlderThanLocal(t *testing.T) {
	if !remoteOlderThanLocal("1.1.8") {
		t.Fatal("older github release must not replace a newer local build")
	}
	if !remoteOlderThanLocal("v1.1.8") {
		t.Fatal("v prefix")
	}
	if !remoteOlderThanLocal("") {
		t.Fatal("missing remote version must not replace the local build")
	}
	if remoteOlderThanLocal(version.Version) {
		t.Fatal("same version is allowed through to the hash check")
	}
	if remoteOlderThanLocal("9.9.9") {
		t.Fatal("newer release must stay eligible")
	}
}
