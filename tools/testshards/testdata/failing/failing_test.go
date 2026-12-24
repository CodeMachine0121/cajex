package failing

import "testing"

func TestGood(*testing.T) {}

func TestBad(t *testing.T) { t.Error("this one is wrong") }

func TestBadToo(t *testing.T) { t.Error("only its whole name may choose it") }
