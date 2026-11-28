package shop

// HelpFAQ is the /help page content (also FAQ JSON-LD for search and AI answer engines).
// Every answer ends in a reason to call – that is the point of the page.
func HelpFAQ(lang string) [][2]string {
	if f, ok := faq[lang]; ok {
		return f
	}
	return faq["en"]
}

var faq = map[string][][2]string{
	"en": {
		{"How do I know which spare part fits my tractor?", "Tell me your tractor brand, model and year, or send a photo of the old part (and its number if visible) on WhatsApp. I check the fit before you pay. This is free, even if you buy nothing."},
		{"Can I get the part cheaper than the price shown?", "Often, yes. Bulk orders, seasonal offers and regular customers get better prices – these are given only on the phone. Call and ask."},
		{"Do you help with government subsidies or loans for machinery?", "Yes. Many implements (rotavator, seed drill, sprayer, power tiller) qualify for state and central farm-mechanisation subsidies. Call me with your district and I will explain the documents and steps."},
		{"What should I check before the kharif / rabi season?", "Engine oil and filters, hydraulic oil, clutch and brake play, tyre pressure, PTO shaft, blades and bearings of implements. Call me before the season – I tell you what is worth replacing and what is not."},
		{"The part is not on the website. Can you get it?", "Most likely. The website shows only part of what we sell. I can source most genuine and quality-tested parts within 1–2 days. Call or WhatsApp a photo."},
		{"How do I pay? Is there online payment?", "No online payment needed. Place an order request, I call you to confirm the price and delivery, then you pay on delivery, by UPI or at the shop."},
	},
	"hi": {
		{"कैसे पता करें कि कौन-सा स्पेयर पार्ट मेरे ट्रैक्टर में लगेगा?", "अपने ट्रैक्टर का ब्रांड, मॉडल और साल बताइए, या पुराने पुर्ज़े की फ़ोटो (और नंबर दिखे तो वह भी) व्हाट्सऐप पर भेजिए। पैसे देने से पहले मैं फ़िटिंग जाँच देता हूँ। यह मुफ़्त है, भले आप कुछ न ख़रीदें।"},
		{"क्या दिखाए गए दाम से सस्ता मिल सकता है?", "अक्सर हाँ। थोक ऑर्डर, सीज़न ऑफ़र और पुराने ग्राहकों को बेहतर दाम मिलता है – यह सिर्फ़ फ़ोन पर मिलता है। कॉल करके पूछिए।"},
		{"क्या आप मशीनों के लिए सरकारी सब्सिडी या लोन में मदद करते हैं?", "हाँ। कई उपकरण (रोटावेटर, सीड ड्रिल, स्प्रेयर, पावर टिलर) पर राज्य और केंद्र की कृषि यंत्रीकरण सब्सिडी मिलती है। अपना ज़िला बताकर कॉल करें, मैं काग़ज़ और तरीका समझा दूँगा।"},
		{"ख़रीफ़ / रबी सीज़न से पहले क्या जाँचना चाहिए?", "इंजन ऑयल और फ़िल्टर, हाइड्रॉलिक ऑयल, क्लच और ब्रेक, टायर का दबाव, PTO शाफ़्ट, उपकरणों के ब्लेड और बेयरिंग। सीज़न से पहले कॉल करें – मैं बताऊँगा क्या बदलना ज़रूरी है और क्या नहीं।"},
		{"पुर्ज़ा वेबसाइट पर नहीं है। क्या आप मँगवा सकते हैं?", "ज़्यादातर हाँ। वेबसाइट पर हमारा पूरा सामान नहीं है। ज़्यादातर असली पुर्ज़े 1–2 दिन में मँगवा देता हूँ। कॉल करें या फ़ोटो व्हाट्सऐप करें।"},
		{"भुगतान कैसे करें? क्या ऑनलाइन पेमेंट है?", "ऑनलाइन पेमेंट की ज़रूरत नहीं। ऑर्डर अनुरोध भेजें, मैं दाम और डिलीवरी पक्की करने के लिए कॉल करूँगा, फिर डिलीवरी पर, UPI से या दुकान पर भुगतान करें।"},
	},
	"mr": {
		{"माझ्या ट्रॅक्टरला कोणता स्पेअर पार्ट बसेल हे कसे कळेल?", "तुमच्या ट्रॅक्टरचा ब्रँड, मॉडेल आणि वर्ष सांगा, किंवा जुन्या पार्टचा फोटो (आणि नंबर दिसत असल्यास तोही) व्हॉट्सॲपवर पाठवा. पैसे देण्याआधी मी फिटिंग तपासतो. हे मोफत आहे, काही विकत घेतले नाही तरी."},
		{"दाखवलेल्या किमतीपेक्षा स्वस्त मिळू शकते का?", "बहुतेक वेळा हो. घाऊक ऑर्डर, हंगामी ऑफर आणि जुन्या ग्राहकांना चांगली किंमत मिळते – ती फक्त फोनवर. कॉल करून विचारा."},
		{"यंत्रांसाठी सरकारी अनुदान किंवा कर्जासाठी मदत करता का?", "हो. अनेक अवजारांवर (रोटाव्हेटर, सीड ड्रिल, फवारणी यंत्र, पॉवर टिलर) राज्य व केंद्राचे कृषी यांत्रिकीकरण अनुदान मिळते. तुमचा जिल्हा सांगून कॉल करा, मी कागदपत्रे आणि पद्धत समजावून सांगेन."},
		{"खरीप / रब्बी हंगामापूर्वी काय तपासावे?", "इंजिन ऑइल आणि फिल्टर, हायड्रॉलिक ऑइल, क्लच आणि ब्रेक, टायरचा दाब, PTO शाफ्ट, अवजारांची पाती आणि बेअरिंग. हंगामापूर्वी कॉल करा – काय बदलणे गरजेचे आहे आणि काय नाही ते सांगेन."},
		{"पार्ट वेबसाइटवर नाही. तुम्ही मागवू शकता का?", "बहुतेक हो. वेबसाइटवर आमचा सर्व माल नाही. बहुतेक अस्सल पार्ट्स 1–2 दिवसांत मागवतो. कॉल करा किंवा फोटो व्हॉट्सॲप करा."},
		{"पैसे कसे द्यायचे? ऑनलाइन पेमेंट आहे का?", "ऑनलाइन पेमेंटची गरज नाही. ऑर्डर विनंती पाठवा, किंमत व डिलिव्हरी निश्चित करण्यासाठी मी कॉल करेन, मग डिलिव्हरीवेळी, UPI ने किंवा दुकानात पैसे द्या."},
	},
}
