package billing

import "starterkit/internal/modules/notifications"

// The wording of billing's messages in Hindi. It must say what the English in messages.go says and fill in the same
// names: a test holds it to that.
var messagesInHindi = map[notifications.Event]map[notifications.Channel]notifications.Wording{
	NewsSubscriptionStarted: {
		notifications.InApp: say("{{.Team}} {{.Plan}} प्लान पर है", "{{.Price}}।"),
		notifications.Email: say("{{.Team}} {{.Plan}} प्लान पर है", `नमस्ते {{.Name}},

टीम {{.Team}} अब {{.Price}} पर {{.Plan}} प्लान पर है:

{{.Link}}`),
	},
	NewsTrialStarted: {
		notifications.InApp: say("{{.Team}} {{.Plan}} प्लान आज़मा रही है", "{{.Until}} तक निःशुल्क, उसके बाद {{.Price}}।"),
		notifications.Email: say("{{.Team}} का निःशुल्क परीक्षण शुरू हुआ", `नमस्ते {{.Name}},

टीम {{.Team}} {{.Plan}} प्लान पर है, जो {{.Until}} तक निःशुल्क है। उसके बाद इसका शुल्क {{.Price}} है:

{{.Link}}`),
	},
	NewsTrialEnding: {
		notifications.InApp: say("{{.Team}} का निःशुल्क परीक्षण {{.Until}} को समाप्त होगा", "उसके बाद {{.Plan}} प्लान का शुल्क {{.Price}} लगेगा।"),
		notifications.Email: say("{{.Team}} का निःशुल्क परीक्षण जल्द समाप्त होगा", `नमस्ते {{.Name}},

टीम {{.Team}} के लिए {{.Plan}} प्लान का निःशुल्क परीक्षण {{.Until}} को समाप्त होगा। उसके बाद पहले इनवॉइस में कर से पहले {{.Price}} लिया जाएगा:

{{.Link}}`),
	},
	NewsSubscriptionEnded: {
		notifications.InApp: say("{{.Team}} का {{.Plan}} प्लान समाप्त", "पहले से जारी इनवॉइस वैसे ही रहेंगे।"),
		notifications.Email: say("{{.Team}} का {{.Plan}} प्लान समाप्त", `नमस्ते {{.Name}},

टीम {{.Team}} अब {{.Plan}} प्लान पर नहीं है। पहले से जारी इनवॉइस वैसे ही रहेंगे:

{{.Link}}`),
	},
	NewsInvoiceIssued: {
		notifications.InApp: say("{{.Team}} के लिए इनवॉइस {{.Number}}", "{{.Amount}}, देय तिथि {{.Due}}।"),
		notifications.Email: say("{{.Team}} के लिए इनवॉइस {{.Number}}", `नमस्ते {{.Name}},

टीम {{.Team}} का इनवॉइस {{.Number}} तैयार है: {{.Amount}}, देय तिथि {{.Due}}।

इसे देखें और डाउनलोड करें:

{{.Link}}`),
	},
	NewsCreditNoteIssued: {
		notifications.InApp: say("{{.Team}} के लिए क्रेडिट नोट {{.Number}}", "इनवॉइस {{.Invoice}} से {{.Amount}} वापस लिए गए।"),
		notifications.Email: say("{{.Team}} के लिए क्रेडिट नोट {{.Number}}", `नमस्ते {{.Name}},

क्रेडिट नोट {{.Number}} टीम {{.Team}} के इनवॉइस {{.Invoice}} से {{.Amount}} वापस लेता है। इसमें से जो आप चुका चुके थे, वह आपके अगले इनवॉइस में काम आएगा:

{{.Link}}`),
	},
	NewsAutopayOn: {
		notifications.InApp: say("{{.Team}} अपने आप भुगतान करती है", "{{.Card}} से, एक बार में {{.Amount}} तक।"),
		notifications.Email: say("{{.Team}} के लिए स्वचालित भुगतान चालू है", `नमस्ते {{.Name}},

टीम {{.Team}} के प्लान इनवॉइस {{.Card}} से लिए जाएँगे, एक बार में {{.Amount}} तक। आप इसे कभी भी रोक सकते हैं:

{{.Link}}`),
	},
	NewsAutopayEnded: {
		notifications.InApp: say("{{.Team}} का स्वचालित भुगतान रुक गया", "{{.Card}} से अब भुगतान नहीं लिया जा सकता।"),
		notifications.Email: say("{{.Team}} का स्वचालित भुगतान रुक गया", `नमस्ते {{.Name}},

टीम {{.Team}} के लिए सहेजे गए {{.Card}} से अब भुगतान नहीं लिया जा सकता। दूसरा कार्ड सहेजे जाने तक इनवॉइस का भुगतान बाकी रहेगा:

{{.Link}}`),
	},
	NewsAutopayFailed: {
		notifications.InApp: say("{{.Number}} के लिए कार्ड से भुगतान नहीं हुआ", "{{.Amount}} का भुगतान नहीं हो पाया।"),
		notifications.Email: say("इनवॉइस {{.Number}} का स्वचालित भुगतान विफल", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} के {{.Amount}} सहेजे गए कार्ड से नहीं लिए जा सके। दोबारा कोशिश हो सकती है; आप अभी भी भुगतान कर सकते हैं:

{{.Link}}`),
	},
	NewsAutopayOverLimit: {
		notifications.InApp: say("इनवॉइस {{.Number}} का भुगतान आपको करना होगा", "{{.Amount}} स्वचालित भुगतान की सीमा से अधिक है।"),
		notifications.Email: say("इनवॉइस {{.Number}} स्वचालित भुगतान की सीमा से अधिक है", `नमस्ते {{.Name}},

टीम {{.Team}} का इनवॉइस {{.Number}} {{.Amount}} का है, जो एक बार में सहेजे गए कार्ड से ली जा सकने वाली राशि से अधिक है। कृपया इसका भुगतान करें:

{{.Link}}`),
	},
	NewsInvoiceOverdue: {
		notifications.InApp: say("इनवॉइस {{.Number}} अतिदेय है", "{{.Amount}} {{.Due}} को देय था।"),
		notifications.Email: say("{{.Team}} का इनवॉइस {{.Number}} अतिदेय है", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} के {{.Amount}} {{.Due}} को देय थे।

अगर आप भुगतान कर चुके हैं, तो उसके दर्ज होने तक कुछ करने की ज़रूरत नहीं:

{{.Link}}`),
	},
	NewsInvoiceCancelled: {
		notifications.InApp: say("इनवॉइस {{.Number}} रद्द किया गया", "इस पर कुछ देय नहीं है।"),
		notifications.Email: say("{{.Team}} का इनवॉइस {{.Number}} रद्द किया गया", `नमस्ते {{.Name}},

टीम {{.Team}} का इनवॉइस {{.Number}} रद्द किया गया। इस पर कुछ देय नहीं है:

{{.Link}}`),
	},
	NewsPaymentReceived: {
		notifications.InApp: say("{{.Number}} का भुगतान मिला", "{{.Amount}} मिले। {{.Outstanding}} देना बाकी है।"),
		notifications.Email: say("इनवॉइस {{.Number}} का भुगतान मिला", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} के लिए {{.Amount}} मिले। {{.Outstanding}} देना बाकी है:

{{.Link}}`),
	},
	NewsPaymentFailed: {
		notifications.InApp: say("{{.Number}} का एक भुगतान विफल रहा", "{{.Amount}} नहीं मिले।"),
		notifications.Email: say("इनवॉइस {{.Number}} का एक भुगतान विफल रहा", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} के लिए {{.Amount}} का भुगतान नहीं मिला:

{{.Link}}`),
	},
	NewsPaymentRefunded: {
		notifications.InApp: say("{{.Number}} पर धन वापसी", "{{.Amount}} लौटाए गए।"),
		notifications.Email: say("इनवॉइस {{.Number}} पर धन वापसी", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} पर {{.Amount}} लौटाए गए:

{{.Link}}`),
	},
	NewsPaymentCancelled: {
		notifications.InApp: say("{{.Number}} का एक रिकॉर्ड सुधारा गया", "{{.Amount}} का रिकॉर्ड रद्द किया गया।"),
		notifications.Email: say("इनवॉइस {{.Number}} का एक रिकॉर्ड सुधारा गया", `नमस्ते {{.Name}},

टीम {{.Team}} के इनवॉइस {{.Number}} पर {{.Amount}} का रिकॉर्ड रद्द किया गया, क्योंकि वह गलती से बना था:

{{.Link}}`),
	},
}
