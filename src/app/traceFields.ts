import { DataFrame, Field, FieldType } from '@grafana/data';

const KEY_VALUE_FIELDS = ['tags', 'serviceTags'];
const STRUCTURED_FIELDS = [...KEY_VALUE_FIELDS, 'logs', 'references', 'stackTraces', 'warnings'];

type ParsedValue = { ok: true; value: unknown } | { ok: false };

const parseStructuredValue = (value: unknown, keyValue: boolean): ParsedValue => {
  if (value === null || value === undefined || value === '') {
    return { ok: true, value: null };
  }
  let parsed = value;
  if (typeof value === 'string') {
    const text = value.trim();
    if (text === 'null') {
      return { ok: true, value: null };
    }
    if (!text.startsWith('[') && !text.startsWith('{')) {
      return { ok: false };
    }
    try {
      parsed = JSON.parse(text);
    } catch {
      return { ok: false };
    }
  }
  if (typeof parsed !== 'object' || parsed === null) {
    return { ok: false };
  }
  if (keyValue && !Array.isArray(parsed)) {
    parsed = Object.keys(parsed)
      .sort()
      .map((key) => ({ key, value: (parsed as Record<string, unknown>)[key] }));
  }
  return { ok: true, value: parsed };
};

const toStructuredField = (field: Field): Field => {
  if (!STRUCTURED_FIELDS.includes(field.name) || (field.type !== FieldType.string && field.type !== FieldType.other)) {
    return field;
  }
  const keyValue = KEY_VALUE_FIELDS.includes(field.name);
  const values: unknown[] = [];
  for (const value of field.values) {
    const result = parseStructuredValue(value, keyValue);
    if (!result.ok) {
      return field;
    }
    values.push(result.value);
  }
  return { ...field, type: FieldType.other, values };
};

/**
 * The traces panel reads tags, logs and the other nested span columns as
 * JSON, but the parsers return nested values as JSON text. This turns those
 * columns back into structured values. A column is left alone unless every
 * value in it is a JSON array or object.
 */
export const applyTraceFieldTypes = (frame: DataFrame): DataFrame => {
  if (!frame.fields.some((field) => STRUCTURED_FIELDS.includes(field.name))) {
    return frame;
  }
  return { ...frame, fields: frame.fields.map(toStructuredField) };
};
