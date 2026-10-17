# Demand: Feishu Approval to Kingdee Productization

## User Request

The user sees recurring Xianyu customer demand for Feishu approval workflows integrated with Kingdee, and wants to productize this into a reusable deliverable that can be sold repeatedly.

## Working Interpretation

Plan a commercial off-the-shelf integration product for Feishu approval ↔ Kingdee Cloud/K3 scenarios, emphasizing reusable configuration, fast delivery, tenant isolation, auditability, and customer-specific mapping rather than one-off custom code.

## Planning Scope

The current conversation is for product需求方案与架构规划, not immediate implementation.

Decisions so far:

- MVP integration direction: Feishu approval completion triggers Kingdee document creation/update.
- First business scope: expense reimbursement / payment request scenarios.
- First Kingdee target: Kingdee Cloud Starry Sky / K3Cloud.
- First delivery model: private deployment package, while reserving a future hybrid connector + central control/licensing architecture.
- First configuration depth: semi-standardized templates for expense reimbursement and payment request, with configurable approval definitions, field mappings, account set, master-data mappings, and defaults.
- First commercial packaging: Docker image or binary package, no source delivery, plus local license file.
- First Kingdee target document scope: payable/payment pre-processing documents such as other payable / payment request class documents, not direct voucher generation.

Key design topics still to clarify:

- whether Feishu native approval is the source of truth or only an approval trigger
- detailed licensing, delivery, monitoring, and support strategy
