package msdata

import (
	"reflect"
	"testing"
)

func TestMetadataKeepsTypedSourceValues(t *testing.T) {
	metadata := Metadata{
		"ionization": {Kind: KindString, Str: "EI", Origin: "global:ionization_mode"},
		"offset":     {Kind: KindString, Str: " 4 "},
		"scan_count": {Kind: KindInt64, I: 3},
		"scale":      {Kind: KindFloat64, F: 1.25},
		"disabled":   {Kind: KindBool, B: false},
	}
	if got := metadata.SortedKeys(); !reflect.DeepEqual(got, []string{"disabled", "ionization", "offset", "scale", "scan_count"}) {
		t.Fatalf("unsorted metadata keys: %v", got)
	}
	for key, want := range map[string]string{"ionization": "EI", "offset": " 4 ", "scan_count": "3", "scale": "1.25", "disabled": "false"} {
		if got := metadata[key].String(); got != want {
			t.Errorf("%s renders %q, want %q", key, got, want)
		}
	}
	for key, want := range map[string]float64{"offset": 4, "scan_count": 3, "scale": 1.25} {
		if got, ok := metadata[key].Float(); !ok || got != want {
			t.Errorf("%s numeric value = %v, %v, want %v", key, got, ok, want)
		}
	}
	if got, ok := metadata["offset"].Int(); !ok || got != 4 {
		t.Errorf("numeric string = %d, %v", got, ok)
	}
	if got, ok := metadata["scan_count"].Int(); !ok || got != 3 {
		t.Errorf("integer metadata = %d, %v", got, ok)
	}
	if _, ok := metadata["scale"].Int(); ok {
		t.Error("fractional metadata was accepted as an integer")
	}
	if _, ok := metadata["ionization"].Float(); ok {
		t.Error("ionization text was accepted as a number")
	}
}

func TestInstrumentFieldsOmitUnobservedValues(t *testing.T) {
	instrument := Instrument{Name: "instrument", Model: "model", DetectorType: "detector", SerialNumber: " "}
	if got := instrument.KnownFields(); !reflect.DeepEqual(got, []string{"name=instrument", "model=model", "detector=detector"}) {
		t.Fatalf("incorrect instrument fields: %v", got)
	}
}

func TestCloneRetainsArraysAndMetadataAcrossReaderReuse(t *testing.T) {
	source := &Spectrum{
		MZ: []float64{49, 50}, Intensity: []float64{3, 8},
		Metadata: Metadata{"instrument": {Kind: KindString, Str: "first"}},
	}
	retained := source.Clone()
	source.MZ[0], source.Intensity[1] = 99, 100
	source.Metadata["instrument"] = MetadataValue{Kind: KindString, Str: "second"}
	if retained.MZ[0] != 49 || retained.Intensity[1] != 8 || retained.Metadata["instrument"].Str != "first" {
		t.Fatalf("reader reuse changed the retained spectrum: %+v", retained)
	}
	stats := retained.Derive()
	if stats.PointCount != 2 || stats.SumIntensity != 11 || stats.MaxIntensity != 8 || stats.MaxIntensityMZ != 50 || stats.MinMZ != 49 || stats.MaxMZ != 50 {
		t.Fatalf("wrong derived statistics: %+v", stats)
	}
}
