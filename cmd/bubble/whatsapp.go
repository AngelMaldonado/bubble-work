//go:build !nowhatsapp

package main

// The WhatsApp channel, compiled into the binary. With `-tags nowhatsapp` it is
// left out: without it there is no whatsmeow dependency nor session to keep.
import _ "github.com/AngelMaldonado/bubble-work/internal/channels/whatsapp"
