"""Writes the login server's settings for the demo, from those for trying out in login/realm.json.

Its secrets are names in ${...}, which Keycloak fills in when it starts. The passwords of reception, nurse
and doctor stay the ones that everybody can read. The administrator gets one of their own.
"""
import json, sys

realm = json.load(open(sys.argv[1]))
realm["sslRequired"] = "all"
realm["displayName"] = "OpenFMR Clinic, demo"
realm["displayNameHtml"] = "OpenFMR Clinic, demo"
# The hint is on the two fields, because the page shows its header in capitals, and passwords are not.
realm["localizationTexts"] = {
    "en": {"loginAccountTitle": "Demo: made-up people only", "usernameOrEmail": "Name: reception, nurse or doctor",
           "password": "Password: reception-practice, nurse-practice or doctor-practice"},
    "ar": {"loginAccountTitle": "نسخة تجريبية: أشخاص وهميون فقط", "usernameOrEmail": "الاسم: reception أو nurse أو doctor",
           "password": "كلمة المرور: reception-practice أو nurse-practice أو doctor-practice"},
}
for user in realm["users"]:
    if user["username"] == "administrator":
        user["credentials"] = [{"type": "password", "value": "${ADMINISTRATOR_PASSWORD}", "temporary": False}]
clinic = next(c for c in realm["clients"] if c["clientId"] == "openfmr-clinic")
clinic["secret"] = "${CLINIC_SECRET}"

# Only the program that fills the empty demo uses this one.
types = ["Practitioner", "Basic", "Patient", "AllergyIntolerance", "Appointment"]
scopes = [f"system/{t}.cru" for t in types]
realm["clientScopes"] += [
    {"name": s, "protocol": "openid-connect", "attributes": {"include.in.token.scope": "true"}} for s in scopes
]
realm["clients"].append({
    "clientId": "demo-seed", "protocol": "openid-connect", "publicClient": False, "secret": "${SEED_SECRET}",
    "serviceAccountsEnabled": True, "standardFlowEnabled": False, "directAccessGrantsEnabled": False,
    "defaultClientScopes": scopes, "optionalClientScopes": [],
    "protocolMappers": [m for m in clinic["protocolMappers"] if m["name"] in ("person", "engine")],
})
# Many people share these logins, so nobody may change their passwords or names.
for name in ("account", "account-console", "admin-cli", "security-admin-console"):
    realm["clients"].append({"clientId": name, "enabled": False, "publicClient": True})
realm["requiredActions"] = [
    {"alias": a, "name": a, "providerId": a, "enabled": False, "defaultAction": False, "priority": 10, "config": {}}
    for a in ("UPDATE_PASSWORD", "UPDATE_PROFILE", "UPDATE_EMAIL", "VERIFY_EMAIL", "CONFIGURE_TOTP", "delete_account",
              "update_user_locale", "webauthn-register", "webauthn-register-passwordless", "VERIFY_PROFILE",
              "delete_credential", "idp_link", "CONFIGURE_RECOVERY_AUTHN_CODES", "TERMS_AND_CONDITIONS")
]
json.dump(realm, sys.stdout)
