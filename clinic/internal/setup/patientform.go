package setup

func init() {
	kinds["patient-form"] = kind{recordType: "Questionnaire", check: checkPatientForm, describe: describeForm}
}
