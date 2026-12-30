package setup

func init() {
	kinds["visit-form"] = kind{recordType: "Questionnaire", check: checkVisitForm, describe: describeForm}
}
