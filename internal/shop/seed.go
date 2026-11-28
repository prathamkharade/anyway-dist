package shop

import (
	"context"
	"log/slog"
)

// Demo accounts (DEMO_MODE=true only). Documented in README / docs/product.md.
const (
	DemoAdminUser     = "admin"
	DemoAdminPassword = "Admin@12345"
	DemoCustomerPhone = "+919000000001"
)

type seedTerm struct{ en, hi, mr string }

// Seed fills an empty catalogue with demo data, demo settings, a demo customer with an order and a callback.
func (m *Module) Seed(ctx context.Context, log *slog.Logger) error {
	if err := m.Auth.EnsureAdmin(ctx, DemoAdminUser, DemoAdminPassword); err != nil {
		return err
	}
	var n int
	if err := m.Repo.pool.QueryRow(ctx, "SELECT count(*) FROM products").Scan(&n); err != nil || n > 0 {
		return err
	}
	log.Info("demo mode: seeding catalogue")
	if err := m.Settings.Save(ctx, map[string]string{
		"owner_name": "Rameshbhau Patil", "phone": "+91 90000 00000", "whatsapp": "+91 90000 00000", "email": "shop@example.com",
		"address": "Shop 12, Market Yard, Near Bus Stand, Baramati, Pune 413102, Maharashtra", "map_url": "https://maps.google.com/?q=Baramati",
		"opens": "09:00", "closes": "19:30", "closed_day": "", "years": "22", "farmers": "8,000+",
		"facebook": "https://facebook.com/", "instagram": "", "youtube": "https://youtube.com/",
		"about_en": "We have been supplying genuine tractor spare parts and farm machinery since 2004.\n\nI started this shop because farmers were losing days – and money – buying the wrong part. So my rule is simple: ask me first, buy only what you need.\n\n• Genuine and quality-tested parts for all major tractor brands\n• Free advice on call or WhatsApp – even if you buy nothing\n• Help with farm-mechanisation subsidy paperwork\n• Delivery to nearby villages",
		"about_hi": "हम 2004 से असली ट्रैक्टर स्पेयर पार्ट्स और खेती की मशीनें दे रहे हैं।\n\nमैंने यह दुकान इसलिए शुरू की क्योंकि किसान ग़लत पुर्ज़ा ख़रीदकर दिन और पैसे दोनों गँवा रहे थे। इसलिए मेरा नियम सीधा है: पहले मुझसे पूछिए, वही ख़रीदिए जो ज़रूरी है।",
		"about_mr": "आम्ही 2004 पासून अस्सल ट्रॅक्टर स्पेअर पार्ट्स आणि शेती यंत्रे पुरवतो.\n\nचुकीचा पार्ट घेऊन शेतकऱ्यांचे दिवस आणि पैसे वाया जात होते, म्हणून मी हे दुकान सुरू केले. माझा नियम सोपा आहे: आधी मला विचारा, गरज असेल तेवढेच घ्या.",
	}); err != nil {
		return err
	}
	brands := map[string]string{}
	for _, b := range []seedTerm{{"Mahindra", "महिंद्रा", "महिंद्रा"}, {"Swaraj", "स्वराज", "स्वराज"}, {"Sonalika", "सोनालिका", "सोनालिका"},
		{"John Deere", "जॉन डियर", "जॉन डियर"}, {"Massey Ferguson", "मैसी फ़र्ग्यूसन", "मॅसी फर्ग्युसन"}, {"Kirloskar", "किर्लोस्कर", "किर्लोस्कर"}} {
		t := &Term{Name: b.en, NameHI: b.hi, NameMR: b.mr}
		if err := m.Repo.SaveTerm(ctx, Brands, t); err != nil {
			return err
		}
		brands[b.en] = t.ID
	}
	cats := map[string]string{}
	subs := map[string]string{}
	tree := []struct {
		cat  seedTerm
		subs []seedTerm
	}{
		{seedTerm{"Tractor spare parts", "ट्रैक्टर स्पेयर पार्ट्स", "ट्रॅक्टर स्पेअर पार्ट्स"}, []seedTerm{
			{"Engine parts", "इंजन पार्ट्स", "इंजिन पार्ट्स"}, {"Clutch & brakes", "क्लच और ब्रेक", "क्लच व ब्रेक"},
			{"Filters", "फ़िल्टर", "फिल्टर"}, {"Hydraulics", "हाइड्रॉलिक्स", "हायड्रॉलिक्स"}, {"Electrical", "इलेक्ट्रिकल", "इलेक्ट्रिकल"}}},
		{seedTerm{"Implements", "कृषि उपकरण", "अवजारे"}, []seedTerm{
			{"Rotavator", "रोटावेटर", "रोटाव्हेटर"}, {"Cultivator", "कल्टीवेटर", "कल्टीव्हेटर"}, {"Seed drill", "सीड ड्रिल", "पेरणी यंत्र"}}},
		{seedTerm{"Sprayers & pumps", "स्प्रेयर और पंप", "फवारणी यंत्र व पंप"}, []seedTerm{
			{"Knapsack sprayer", "पीठ स्प्रेयर", "पाठीवरचा फवारा"}, {"Water pump", "पानी का पंप", "पाण्याचा पंप"}}},
		{seedTerm{"Tyres & batteries", "टायर और बैटरी", "टायर व बॅटरी"}, []seedTerm{
			{"Tractor tyres", "ट्रैक्टर टायर", "ट्रॅक्टर टायर"}, {"Batteries", "बैटरी", "बॅटरी"}}},
	}
	for _, c := range tree {
		ct := &Term{Name: c.cat.en, NameHI: c.cat.hi, NameMR: c.cat.mr}
		if err := m.Repo.SaveTerm(ctx, Categories, ct); err != nil {
			return err
		}
		cats[c.cat.en] = ct.ID
		for _, s := range c.subs {
			st := &Term{CategoryID: ct.ID, Name: s.en, NameHI: s.hi, NameMR: s.mr}
			if err := m.Repo.SaveTerm(ctx, Subcategories, st); err != nil {
				return err
			}
			subs[s.en] = st.ID
		}
	}
	type sp struct {
		brand, cat, sub, name string
		price, orig           int64
		unit                  int
		stock                 string
		qty                   int
		desc                  string
	}
	products := []sp{
		{"Mahindra", "Tractor spare parts", "Clutch & brakes", "Clutch plate assembly 11 inch for Mahindra 575 DI / 475 DI / Arjun 555 – heavy duty, ceramic buttons", 485000, 560000, 1, "in_stock", 6,
			"Heavy-duty 11-inch clutch plate for Mahindra 575 DI, 475 DI and Arjun 555.\n\n• Ceramic buttons – longer life in puddling and haulage\n• Smooth engagement, less slipping under load\n• Direct fit, no modification\n\nNot sure about your model year? Call me before ordering – I will check the fit for free."},
		{"Mahindra", "Tractor spare parts", "Filters", "Engine oil filter for Mahindra 265 / 275 / 475 / 575 (pack of 2)", 76000, 90000, 2, "in_stock", 40,
			"Pack of 2 spin-on oil filters.\n\nChange every 250 hours or each season – whichever comes first. Ask for the combined filter kit price on call."},
		{"Swaraj", "Tractor spare parts", "Engine parts", "Piston and ring set Swaraj 855 FE (standard size)", 620000, 0, 1, "low", 2,
			"Complete piston with ring set and pin for Swaraj 855 FE.\n\nTell me if your engine was re-bored before – oversize sets are also available."},
		{"Swaraj", "Tractor spare parts", "Hydraulics", "Hydraulic pump assembly Swaraj 735 / 744", 1450000, 1690000, 1, "on_order", 0,
			"Gear-type hydraulic pump for Swaraj 735 and 744.\n\nSymptoms of a worn pump: slow lift, implement drops, whining noise. Call me – it may only need a seal kit."},
		{"Sonalika", "Tractor spare parts", "Electrical", "Self starter motor 12V Sonalika DI 745 / 750", 790000, 0, 1, "in_stock", 3,
			"12V starter motor, direct fit for Sonalika DI 745 / DI 750.\n\nTip: a weak battery causes most starting problems – check the battery first. I can test it at the shop."},
		{"John Deere", "Tractor spare parts", "Filters", "Air filter element (primary + safety) for John Deere 5050D / 5310", 185000, 210000, 1, "in_stock", 12,
			"Primary and safety element set.\n\nIn dusty rotavator work, clean the primary every week and replace each season."},
		{"Massey Ferguson", "Tractor spare parts", "Clutch & brakes", "Brake shoe set MF 241 DI / 1035 DI", 145000, 0, 1, "out_of_stock", 0,
			"Brake lining set for Massey Ferguson 241 DI and 1035 DI. Sold as a set for both sides."},
		{"Mahindra", "Implements", "Rotavator", "Mahindra Gyrovator ZLX+ 6 feet, 42 blades – for 45–55 HP tractors", 13500000, 14800000, 1, "in_stock", 2,
			"Mahindra Gyrovator ZLX+ rotary tiller.\n\n• Working width 6 ft, 42 L-type blades\n• Multi-speed gearbox\n• Suitable for 45–55 HP tractors\n\nEligible for farm-mechanisation subsidy in many states. Call me – I help with the paperwork."},
		{"Sonalika", "Implements", "Cultivator", "Spring-loaded cultivator 9 tyne", 2650000, 2900000, 1, "in_stock", 4,
			"9-tyne spring-loaded cultivator. Springs protect the tynes on stony soil."},
		{"John Deere", "Implements", "Seed drill", "Seed-cum-fertiliser drill 9 row", 5500000, 0, 1, "on_order", 0,
			"9-row seed-cum-fertiliser drill for wheat, soybean and gram. Calibration done at the shop on delivery."},
		{"Kirloskar", "Sprayers & pumps", "Water pump", "Kirloskar 5 HP openwell submersible monoset pump", 1850000, 2100000, 1, "in_stock", 5,
			"5 HP openwell submersible pump.\n\nTell me your well depth and pipe distance – I will tell you if 5 HP is right or if a smaller pump will save you electricity."},
		{"Kirloskar", "Sprayers & pumps", "Water pump", "Kirloskar 3 HP petrol-kerosene water pump set", 2190000, 0, 1, "low", 1,
			"Portable 3 HP engine pump set for areas without reliable electricity."},
		{"Mahindra", "Sprayers & pumps", "Knapsack sprayer", "Battery knapsack sprayer 16 litre, 12V 8Ah (pack of 1)", 320000, 450000, 1, "in_stock", 15,
			"16-litre battery sprayer with 3 nozzles. One charge sprays about 12–15 tanks."},
		{"Swaraj", "Tyres & batteries", "Tractor tyres", "Rear tractor tyre 13.6-28, 12 ply", 2150000, 2400000, 1, "in_stock", 8,
			"13.6-28 rear tyre, 12 ply. Ask on call for the pair price and exchange value of your old tyres."},
		{"Sonalika", "Tyres & batteries", "Batteries", "Tractor battery 88Ah with 36 months warranty", 780000, 860000, 1, "in_stock", 6,
			"88Ah heavy-duty battery. Exchange price for your old battery is given on call."},
		{"Massey Ferguson", "Tractor spare parts", "Engine parts", "Water pump assembly with gasket MF 1035 DI / 241 DI", 245000, 0, 1, "in_stock", 5,
			"Complete water pump with gasket. Overheating? Check fan belt tension first – call me and I will guide you."},
	}
	var first string
	for _, p := range products {
		pr := &Product{BrandID: brands[p.brand], CategoryID: cats[p.cat], SubcategoryID: subs[p.sub], Name: p.name, Price: p.price,
			Unit: p.unit, Description: p.desc, Photos: []string{}, Active: true, StockStatus: p.stock, StockQty: p.qty}
		if p.orig > 0 {
			o := p.orig
			pr.Original = &o
		}
		if err := m.Repo.SaveProduct(ctx, pr); err != nil {
			return err
		}
		if first == "" {
			first = pr.ID
		}
	}
	uid, err := m.Auth.EnsureCustomer(ctx, DemoCustomerPhone, "Suresh Jadhav", "At post Malegaon, Tal. Baramati, Dist. Pune 413115")
	if err != nil {
		return err
	}
	if err := m.Orders.Create(ctx, &Order{OwnerID: uid, Name: "Suresh Jadhav", Address: "At post Malegaon, Tal. Baramati, Dist. Pune 413115",
		Note: "Please call after 6 pm.", Items: []OrderItem{{ProductID: &first, Name: products[0].name, Price: products[0].price, Unit: 1, Qty: 1}}}); err != nil {
		return err
	}
	return m.Orders.AddCallback(ctx, "", &Callback{Name: "Vitthal More", Phone: "+919000000002", Topic: "subsidy", PreferredTime: "evening"})
}
