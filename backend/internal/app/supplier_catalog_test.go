package app

import "testing"

func TestSupplierOfficialPrice(t *testing.T) {
	row := ohlaoPlazaRow{RawJSON: `{"group":{"rate_multiplier":1.25}}`, OfficialJSON: `{"input_price":0.000004,"output_price":0.000020}`}
	item := SupplierPlazaModel{ChannelName: "ISaint", BillingMode: "token", InputPrice: 8, OutputPrice: 40}
	applyISaintPricing(&item, row)
	if item.GroupRatio != 1.25 || item.DirectPrice != "输入 $5.0000 / 输出 $25.0000 每百万（官方价 × 1.25）" {
		t.Fatal(item)
	}
	applyISaintPricing(&item, ohlaoPlazaRow{})
	if item.InputPrice != 0 || item.OutputPrice != 0 {
		t.Fatal(item)
	}
	other := SupplierPlazaModel{ChannelName: "NewToken", BillingMode: "token", InputPrice: 8}
	applyISaintPricing(&other, row)
	if other.InputPrice != 8 {
		t.Fatal(other)
	}
}

func TestSupplierCatalogBaseline(t *testing.T) {
	first := SupplierSnapshot{ModelPlaza: []SupplierPlazaModel{{ModelName: "a"}}}
	missing := SupplierSnapshot{}
	carrySupplierBaseline(&missing, &first)
	next := SupplierSnapshot{ModelPlaza: []SupplierPlazaModel{{ModelName: "b"}, {ModelName: "a"}}}
	carrySupplierBaseline(&next, &missing)
	same := SupplierSnapshot{ModelPlaza: []SupplierPlazaModel{{ModelName: "a"}, {ModelName: "b"}}}
	carrySupplierBaseline(&same, &next)
	if len(same.PreviousModelPlaza) != 1 || same.PreviousModelPlaza[0].ModelName != "a" {
		t.Fatal(same)
	}
}
