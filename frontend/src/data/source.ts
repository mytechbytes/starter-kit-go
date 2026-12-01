// What a list is asked for and answers, and what a refusal looks like.

export interface ListParams {
  page: number
  pageSize: number
  /** A column, with "-" in front for the largest first. */
  sort: string
  search: string
  filters: Record<string, string>
}

export interface ListResult<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}

/** A refusal to show to the person. */
export class DataError extends Error {
  constructor(
    message: string,
    /** What is wrong with each input named, so that forms can say it there. */
    readonly fields: Record<string, string> = {},
    /** The HTTP status; 0 when the server was not reached. */
    readonly status = 400,
    /** The server's name for the kind of refusal, such as "forbidden". */
    readonly code = '',
  ) {
    super(message)
  }
}
