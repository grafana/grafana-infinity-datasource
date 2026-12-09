import { FieldType, toDataFrame } from '@grafana/data';
import { applyTraceFieldTypes } from '@/app/traceFields';
import { JSONParser } from '@/app/parsers/JSONParser';
import type { InfinityQuery } from '@/types';

const buildFrame = (fields: Array<{ name: string; type: FieldType; values: unknown[] }>) => toDataFrame({ fields });

describe('applyTraceFieldTypes', () => {
  it('parses tags and logs from JSON text', () => {
    const frame = buildFrame([
      { name: 'spanID', type: FieldType.string, values: ['s1', 's2'] },
      { name: 'tags', type: FieldType.string, values: ['[{"key":"http.method","value":"GET"}]', '[]'] },
      { name: 'logs', type: FieldType.string, values: ['[{"timestamp":1,"fields":[{"key":"event","value":"start"}]}]', '[]'] },
    ]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].type).toBe(FieldType.string);
    expect(result.fields[1].type).toBe(FieldType.other);
    expect(result.fields[1].values).toEqual([[{ key: 'http.method', value: 'GET' }], []]);
    expect(result.fields[2].type).toBe(FieldType.other);
    expect(result.fields[2].values).toEqual([[{ timestamp: 1, fields: [{ key: 'event', value: 'start' }] }], []]);
  });

  it('turns an object of tags into key and value pairs', () => {
    const frame = buildFrame([{ name: 'tags', type: FieldType.string, values: ['{"zone":"a","http.status":200}'] }]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].values).toEqual([
      [
        { key: 'http.status', value: 200 },
        { key: 'zone', value: 'a' },
      ],
    ]);
  });

  it('converts values that are already structured', () => {
    const frame = buildFrame([{ name: 'serviceTags', type: FieldType.other, values: [{ region: 'eu' }] }]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].values).toEqual([[{ key: 'region', value: 'eu' }]]);
  });

  it('keeps missing values empty', () => {
    const frame = buildFrame([{ name: 'tags', type: FieldType.string, values: ['[{"key":"a","value":"b"}]', ''] }]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].type).toBe(FieldType.other);
    expect(result.fields[0].values).toEqual([[{ key: 'a', value: 'b' }], null]);
  });

  it('leaves a column alone when it holds plain text', () => {
    const frame = buildFrame([{ name: 'tags', type: FieldType.string, values: ['env=prod', 'env=dev'] }]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].type).toBe(FieldType.string);
    expect(result.fields[0].values).toEqual(['env=prod', 'env=dev']);
  });

  it('leaves a column alone when it holds broken JSON', () => {
    const frame = buildFrame([{ name: 'logs', type: FieldType.string, values: ['[{"timestamp":1}]', '[{'] }]);

    const result = applyTraceFieldTypes(frame);

    expect(result.fields[0].type).toBe(FieldType.string);
  });

  it('returns frames without nested columns untouched', () => {
    const frame = buildFrame([{ name: 'spanID', type: FieldType.string, values: ['s1'] }]);

    expect(applyTraceFieldTypes(frame)).toBe(frame);
  });
});

describe('trace results from the JSON parser', () => {
  const target: InfinityQuery = { refId: 'A', type: 'json', source: 'inline', data: '', format: 'trace', root_selector: '', columns: [] };

  it('hands tags and logs to the traces panel as structured values', () => {
    const spans = [
      { spanID: 's1', tags: [{ key: 'http.method', value: 'GET' }], logs: [{ timestamp: 1, fields: [{ key: 'event', value: 'start' }] }] },
      { spanID: 's2', tags: { zone: 'a' }, logs: [] },
    ];

    const frame = applyTraceFieldTypes(toDataFrame(new JSONParser(spans, target).toTable()));

    const tags = frame.fields.find((f) => f.name === 'tags')!;
    const logs = frame.fields.find((f) => f.name === 'logs')!;
    expect(tags.type).toBe(FieldType.other);
    expect(tags.values).toEqual([[{ key: 'http.method', value: 'GET' }], [{ key: 'zone', value: 'a' }]]);
    expect(logs.values).toEqual([[{ timestamp: 1, fields: [{ key: 'event', value: 'start' }] }], []]);
  });
});
