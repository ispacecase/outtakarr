package adapter

import (
	"reflect"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func TestWantedNeverReachesFurther(t *testing.T) {
	pack := []model.MFile{{Units: []string{"1"}, Size: 5}, {Units: []string{"2"}, Size: 6}, {Units: []string{"2", "3"}, Size: 7}, {Size: 9}}
	for _, c := range []struct {
		units []string
		want  []int
	}{{[]string{"1"}, []int{0}}, {[]string{"1", "2"}, []int{0, 1}}, {[]string{"2", "3"}, []int{1, 2}}, {[]string{"9"}, nil}, {nil, []int{3}}} {
		if got := Wanted(pack, c.units); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %v", c.units, got)
		}
	}
}
