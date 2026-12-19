{{.stock_prompt}}{{if and .review_id .has_remarks}}

After the changes requested in this review are done and before any other work, run the `review-rules` skill for review {{.review_id}}. This step is required even though the review is approved.{{if .cleanup_cmd}} The skill deletes the review at the end with `{{.cleanup_cmd}}`.{{end}}{{end}}
