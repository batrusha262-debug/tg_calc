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
print("Shortcut verified", len(actions), "actions")
