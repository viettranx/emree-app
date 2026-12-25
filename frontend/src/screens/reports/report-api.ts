// The types of the reports, from the two Go packages they come from.
import type { Change as AnyChange, Outline } from '../../api/localai/internal/report';

export type { Card, Choice, Column as ColumnSample, Dimension, Draft, Empty, Guessed, Instead, Library, Named, Note as PageNote, Opened, Page, Query, Question, Role as RoleColumn, TableNeed } from '../../api/localai/internal/reports';
export type Block = Outline;
/** A change of one part by hand. What else Go takes is only for the assistant. */
export type Change = Pick<AnyChange, 'op' | 'block' | 'value' | 'to'>;
