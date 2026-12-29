package handler

import "testing"

func TestExtraVehicleDiesel(t *testing.T) {
	js := `{"crane":{"enabled":true,"diesel":"12.5"},"jcb":{"enabled":true,"diesel":7},"tractor":{"enabled":false,"diesel":"99"},"tipper":{"enabled":true}}`
	got, err := extraVehicleDiesel(js)
	if err != nil || got != 19.5 {
		t.Fatalf("got %v, %v; want 19.5", got, err)
	}
	if v, err := extraVehicleDiesel(""); v != 0 || err != nil {
		t.Fatalf("empty: %v %v", v, err)
	}
	if v, _ := extraVehicleDiesel(`{"crane":{"enabled":true,"diesel":""}}`); v != 0 {
		t.Fatalf("blank diesel should be 0, got %v", v)
	}
	if _, err := extraVehicleDiesel(`{"crane":{"enabled":true,"diesel":"-3"}}`); err == nil {
		t.Fatal("negative diesel must be rejected")
	}
}
