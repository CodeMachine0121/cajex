package passing

import (
	"fmt"
	"testing"
)

func TestOne(*testing.T)   {}
func TestTwo(*testing.T)   {}
func TestThree(*testing.T) {}

func Example() {
	fmt.Println("shown")
	// Output: shown
}

func BenchmarkNothing(*testing.B) {}
