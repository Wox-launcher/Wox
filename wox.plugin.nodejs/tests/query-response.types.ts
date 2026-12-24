import type { QueryEmptyState, QueryResponse, QueryReturn } from "../types/index.js"

const empty: QueryEmptyState = { Title: "i18n:none", SubTitle: "Add one" }
export const queryResponses: QueryReturn[] = [[], { Results: [] }, { Results: [], EmptyState: { Title: "No matches" } }, { Results: [], EmptyState: empty }]

// @ts-expect-error EmptyState requires a title.
export const missingTitle: QueryResponse = { Results: [], EmptyState: { SubTitle: "Add one" } }
