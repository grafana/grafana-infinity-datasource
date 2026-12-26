import React from 'react';
import { InlineFormLabel } from '@grafana/ui';
import { StringArrayInput } from '@/components/extended/StringArrayInput';
import type { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import type { InfinityOptions } from '@/types';

type AllowedPathsEditorProps = DataSourcePluginOptionsEditorProps<InfinityOptions>;

export const AllowedPathsEditor = ({ options, onOptionsChange }: AllowedPathsEditorProps) => {
  return (
    <>
      <p>
        Restrict the URL paths that queries may request. If empty, any path is allowed. The path is percent-decoded and must match an entry entirely (case-sensitive); <code>*</code> matches any
        characters including <code>/</code> (e.g. <code>/api/v1/reports/*</code>). Prefix an entry with <code>regex:</code> to use a regular expression (e.g.{' '}
        <code>regex:/api/v[0-9]+/reports(/.*)?</code>). Paths containing <code>.</code> or <code>..</code> segments are always rejected.
      </p>
      <div className="gf-form">
        <InlineFormLabel width={10} tooltip="List of allowed URL paths. ex: /api/v1/reports/*">
          Allowed paths
        </InlineFormLabel>
        <StringArrayInput
          placeholder="/api/v1/reports/*"
          value={options.jsonData.allowedPaths || []}
          onChange={(allowedPaths) => onOptionsChange({ ...options, jsonData: { ...options.jsonData, allowedPaths } })}
          addButtonText="Add path"
        />
      </div>
    </>
  );
};
