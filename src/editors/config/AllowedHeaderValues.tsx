import React from 'react';
import { Button, InlineFormLabel, Input, Stack, TagsInput } from '@grafana/ui';
import type { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import type { AllowedHeaderValues, InfinityOptions } from '@/types';

type AllowedHeaderValuesEditorProps = DataSourcePluginOptionsEditorProps<InfinityOptions>;

export const AllowedHeaderValuesEditor = ({ options, onOptionsChange }: AllowedHeaderValuesEditorProps) => {
  const rules = options.jsonData.allowedHeaderValues || [];
  const update = (allowedHeaderValues: AllowedHeaderValues[]) => {
    onOptionsChange({ ...options, jsonData: { ...options.jsonData, allowedHeaderValues } });
  };
  const updateRule = (index: number, rule: AllowedHeaderValues) => update(rules.map((r, i) => (i === index ? rule : r)));
  return (
    <>
      <p>
        Restrict the values a query or dashboard may set for specific headers. Requests whose header value matches none of the allowed values are rejected. Matching is case-insensitive and{' '}
        <code>*</code> matches any characters (e.g. <code>application/*</code>). Wrap a value in slashes or prefix it with <code>regex:</code> to use a regex that must match the whole value (e.g.{' '}
        <code>/application\/(json|xml)/</code> or <code>regex:application/(json|xml)</code>). Headers without a rule here are not checked.
      </p>
      {rules.map((rule, index) => (
        <Stack key={index} direction="row" gap={0.5} alignItems="flex-start">
          <InlineFormLabel width={6}>Header</InlineFormLabel>
          <Input width={20} value={rule.name} placeholder="Accept" aria-label="Header name" onChange={(e) => updateRule(index, { ...rule, name: e.currentTarget.value })} />
          <InlineFormLabel width={8}>Allowed values</InlineFormLabel>
          <TagsInput placeholder="application/json (enter key to add)" tags={rule.values || []} onChange={(values = []) => updateRule(index, { ...rule, values })} />
          <Button
            icon="trash-alt"
            variant="destructive"
            aria-label="Remove header rule"
            fill="outline"
            onClick={(e) => {
              update(rules.filter((_, i) => i !== index));
              e.preventDefault();
            }}
          />
        </Stack>
      ))}
      <Button
        variant="secondary"
        icon="plus"
        onClick={(e) => {
          update([...rules, { name: '', values: [] }]);
          e.preventDefault();
        }}
      >
        Add header rule
      </Button>
    </>
  );
};
