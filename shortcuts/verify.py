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
# Direct send. Only the device credential may be read or written.
for action, key in [("documentpicker.open", "WFGetFilePath"), ("documentpicker.save", "WFFileDestinationPath")]:
    files = parameters(action)
    assert files and all(v[key].endswith("-key.txt") for v in files), "unexpected queue file"
assert len(parameters("documentpicker.save")) == 1, "save only when pairing"
assert not any(parameters(name) for name in ("notification", "showresult", "showtext", "shownotification"))
assert all(term not in str(actions) for term in ("-next.txt", "previous", "Повторить отправку", "Новая операция"))
for field, var in {"request_id": "uid", "category": "category", "amount": "amount", "occurred_at": "instant"}.items():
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
assert fields(expense["WFJSONValues"])["occurred_at"]["attachmentsByRange"]["{0, 1}"]["VariableName"] == "instant"

# JSON fields must use Get Dictionary Value. Property lookups silently
# return an empty value for keys such as token on the HTTP response.
expected_keys = {
    "pair": {"token", "code", "url"},
    "response": {"status", "error"},
}
for source, expected in expected_keys.items():
    keys = {
        p["WFDictionaryKey"] for p in parameters("getvalueforkey")
        if p["WFInput"]["Value"].get("VariableName") == source
        and p["WFGetDictionaryValueType"] == "Value"
    }
    assert keys == expected, f"{source}: expected dictionary keys {expected}, got {keys}"

# Confirm control flow in the compiled file, independently of variable names in the source.
def index(param):
    return next(i for i, a in enumerate(actions) if a["WFWorkflowActionParameters"] is param)


def action_name(i):
    return actions[i]["WFWorkflowActionIdentifier"].rsplit(".", 1)[-1]


start, end = parameters("repeat.count")
assert start["WFRepeatCount"] > 1 and start["GroupingIdentifier"] == end["GroupingIdentifier"]
assert index(start) < index(expense) < index(end)
for var in ("uid", "amount", "instant", "category"):
    assignments = [index(p) for p in parameters("setvariable") if p["WFVariableName"] == var]
    assert len(assignments) == 1 and assignments[0] < index(start), var
assert index(parameters("ask")[0]) < index(start)
save, = parameters("documentpicker.save")
assert save["WFInput"]["Value"]["VariableName"] == "credential"
assert index(start) < index(pair) < index(save) < index(expense)
setup = actions[index(pair)-1]["WFWorkflowActionParameters"]
guard, = setup["WFConditions"]["Value"]["WFActionParameterFilterTemplates"]
assert guard["WFInput"]["Variable"]["Value"]["VariableName"] == "key"
assert guard["WFCondition"] == 4 and guard["WFConditionalActionString"] == "setup"
assert any(a["WFWorkflowActionParameters"].get("GroupingIdentifier") == setup["GroupingIdentifier"]
           and a["WFWorkflowActionParameters"].get("WFControlFlowMode") == 2
           for a in actions[index(save)+1:index(expense)])
menu, retry, done, close = parameters("choosefrommenu")
assert [retry["WFMenuItemTitle"], done["WFMenuItemTitle"]] == ["Повторить", "Уже внесено"]
assert index(expense) < index(menu) < index(retry) < index(done) < index(close) < index(end)
assert action_name(index(done)+1) == "exit"
assert "exit" not in [action_name(i) for i in range(index(retry)+1, index(done))]
success = next(p for p in parameters("conditional") if "saved" in str(p) and "canceled" in str(p))
checks = success["WFConditions"]["Value"]
assert checks["WFActionParameterFilterPrefix"] == 0
assert all(c["WFCondition"] == 4 and c["WFInput"]["Variable"]["Value"]["VariableName"] == "status"
           for c in checks["WFActionParameterFilterTemplates"])
assert index(expense) < index(success) < index(menu)
assert action_name(index(success)+1) == "exit"
assert not any("alert" in action_name(i) for i in range(index(expense), index(end)))

print("Shortcut verified", len(actions), "actions")
