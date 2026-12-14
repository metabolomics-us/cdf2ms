package netcdfio

import (
	"reflect"
	"testing"

	"github.com/metabolomics-us/cdf2ms/pkg/testutil"
)

func TestCDF5IntegerTypesInFixedAndRecordVariables(t *testing.T) {
	cases := []struct {
		name string
		kind testutil.NCType
		data any
		want []int64
	}{
		{"byte", testutil.NCByte, []int8{-120, 12}, []int64{-120, 12}},
		{"ubyte", testutil.NCUByte, []uint8{240, 12}, []int64{240, 12}},
		{"short", testutil.NCShort, []int16{-30000, 12}, []int64{-30000, 12}},
		{"ushort", testutil.NCUShort, []uint16{60000, 12}, []int64{60000, 12}},
		{"int", testutil.NCInt, []int32{-2000000000, 12}, []int64{-2000000000, 12}},
		{"uint", testutil.NCUInt, []uint32{4000000000, 12}, []int64{4000000000, 12}},
		{"int64", testutil.NCInt64, []int64{-1 << 42, 12}, []int64{-1 << 42, 12}},
		{"uint64", testutil.NCUInt64, []uint64{1 << 42, 12}, []int64{1 << 42, 12}},
	}
	spec := testutil.FileSpec{
		Version: 5,
		NumRecs: 2,
		Dims:    []testutil.Dim{{Name: "record", Unlimited: true}, {Name: "fixed", Size: 2}},
		Global:  make(map[string]testutil.Attr),
	}
	for _, tc := range cases {
		spec.Global[tc.name] = testutil.Attr{Type: tc.kind, Ints: tc.want}
		for _, dimension := range []string{"record", "fixed"} {
			spec.Vars = append(spec.Vars, testutil.Var{
				Name: tc.name + "_" + dimension, Type: tc.kind, Dims: []string{dimension}, Data: tc.data,
			})
		}
	}
	file, err := Open(writeTemp(t, spec))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := file.Globals[tc.name].Ints; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("attribute = %v, want %v", got, tc.want)
			}
			for _, dimension := range []string{"record", "fixed"} {
				variable, err := file.Var(tc.name + "_" + dimension)
				if err != nil {
					t.Fatal(err)
				}
				got, err := file.ReadInts(variable, 0, 2)
				if err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s integers = %v, %v; want %v", dimension, got, err, tc.want)
				}
				floats, err := file.ReadFloats(variable, 0, 2, nil)
				wantFloats := []float64{float64(tc.want[0]), float64(tc.want[1])}
				if err != nil || !reflect.DeepEqual(floats, wantFloats) {
					t.Errorf("%s floats = %v, %v; want %v", dimension, floats, err, wantFloats)
				}
			}
		})
	}
}
