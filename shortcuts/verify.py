"""Check the unsigned Shortcut before sharing it or testing an import."""
import plistlib
import re
import sys
from pathlib import Path

actions = plistlib.loads(Path(sys.argv[1]).read_bytes())["WFWorkflowActions"]


def parameters(name):
    return [a["WFWorkflowActionParameters"] for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions." + name]


def fields(parameter):
    items = parameter["Value"]["WFDictionaryFieldValueItems"]
    return {i["WFKey"]["Value"]["string"]: i["WFValue"]["Value"] for i in items}


pair, expense = parameters("downloadurl")
assert pair["WFHTTPMethod"] == expense["WFHTTPMethod"] == "POST"
assert pair["WFURL"]["Value"]["string"].endswith("/api/pair")
assert "WFHTTPHeaders" not in pair
assert expense["WFURL"]["Value"]["string"].endswith("/api/expenses")
assert set(fields(expense["WFJSONValues"])) == {"category", "amount", "occurred_at", "request_id"}
bindings = fields(expense["WFJSONValues"])
for field, var in {"request_id": "identifier", "category": "typeCode", "amount": "cost", "occurred_at": "when"}.items():
    assert bindings[field]["attachmentsByRange"]["{0, 1}"]["VariableName"] == var, field
categories = fields(parameters("dictionary")[0]["WFItems"])
assert {v["string"] for v in categories.values()} == {
    "food", "cafe", "transport", "home", "health", "fun", "other",
    "in_salary", "in_bonus", "in_work", "in_gift", "in_other",
}, "income and expense choices"
auth = fields(expense["WFHTTPHeaders"])["Authorization"]
assert auth["string"] == "Bearer \ufffc"
assert auth["attachmentsByRange"]["{7, 1}"]["VariableName"] == "key"
assert parameters("ask")[0]["WFInputType"] == "Number"
assert all(not action["WFAskWhereToSave"] for action in parameters("documentpicker.save"))
assert "FAMILY_HOST" not in str(actions)
# Replacing a match with empty text still returns an item in Shortcuts.
# Check the actual compiled rule and its explicit string comparison.
clean, validate = parameters("text.replace")[:2]


def replace(action, text):
    assert action["WFReplaceTextRegularExpression"]
    return re.sub(action["WFReplaceTextFind"], action["WFReplaceTextReplace"], text)


for raw in ("250", "250,0", "250,00", "250.05", "1 250", "1\u202f250,50", "0,01", "999999999.99"):
    assert replace(validate, replace(clean, raw)) == "valid", raw
for raw in ("", "0", "00,00", "-250", "250,001", "250.", "1000000000"):
    assert replace(validate, replace(clean, raw)) != "valid", raw

conditions = [p["WFConditions"]["Value"]["WFActionParameterFilterTemplates"]
              for p in parameters("conditional") if "WFConditions" in p]
assert any(len(group) == 1 and group[0]["WFCondition"] == 5
           and group[0].get("WFConditionalActionString") == "valid"
           and group[0]["WFInput"]["Variable"]["Value"]["VariableName"] == "validation"
           for group in conditions), "compare the validation result with valid"

# The iOS format selector and the custom pattern are separate fields.
dates = parameters("format.date")
assert len(dates) == 1, "expected one source for time and ID"
for date in dates:
    assert date["WFDateFormatStyle"] == date["WFDateFormat"] == "Custom", "date format selector"
    assert date["WFDate"]["Value"]["attachmentsByRange"]["{0, 1}"]["Type"] == "CurrentDate"
assert dates[0]["WFDateFormatString"] == "yyyy-MM-dd'T'HH:mm:ss.SSSXXXXX"
assert fields(expense["WFJSONValues"])["occurred_at"]["attachmentsByRange"]["{0, 1}"]["VariableName"] == "when"

# JSON fields must use Get Dictionary Value. Property lookups silently
# return an empty value for keys such as token on the HTTP response.
expected_keys = {
    "pair": {"token", "code", "url"},
    "data": {"amount", "category", "occurred_at", "request_id", "previous"},
    "response": {"status", "message", "error"},
}
for source, expected in expected_keys.items():
    keys = {
        p["WFDictionaryKey"] for p in parameters("getvalueforkey")
        if p["WFInput"]["Value"].get("VariableName") == source
        and p["WFGetDictionaryValueType"] == "Value"
    }
    assert keys == expected, f"{source}: expected dictionary keys {expected}, got {keys}"

print("Shortcut verified", len(actions), "actions")
