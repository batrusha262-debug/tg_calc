"""Check the unsigned Shortcut before sharing it or testing an import."""
import plistlib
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
auth = fields(expense["WFHTTPHeaders"])["Authorization"]
assert auth["string"] == "Bearer \ufffc"
assert auth["attachmentsByRange"]["{7, 1}"]["VariableName"] == "key"
assert parameters("ask")[0]["WFInputType"] == "Number"
assert all(not action["WFAskWhereToSave"] for action in parameters("documentpicker.save"))
assert "FAMILY_HOST" not in str(actions)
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
