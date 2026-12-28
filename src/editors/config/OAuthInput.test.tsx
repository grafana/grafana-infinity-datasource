import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { OAuthInputsEditor } from '@/editors/config/OAuthInput';
import type { DataSourceSettings } from '@grafana/data';
import type { InfinityOptions, OAuth2Props } from '@/types';

const setup = (oauth2: OAuth2Props) => {
  const onOptionsChange = jest.fn();
  const options = { jsonData: { auth_method: 'oauth2', oauth2 }, secureJsonFields: {}, secureJsonData: {} } as unknown as DataSourceSettings<InfinityOptions, {}>;
  render(<OAuthInputsEditor options={options} onOptionsChange={onOptionsChange} />);
  const lastOAuth2 = (): OAuth2Props => onOptionsChange.mock.lastCall?.[0].jsonData.oauth2;
  return { onOptionsChange, lastOAuth2 };
};

describe('OAuthInputsEditor login endpoint', () => {
  it('should not render the login fields for other grant types', () => {
    setup({ oauth2_type: 'client_credentials' });
    expect(screen.queryByPlaceholderText('Login URL')).not.toBeInTheDocument();
  });

  it('should select the login endpoint grant type', () => {
    const { lastOAuth2 } = setup({ oauth2_type: 'client_credentials' });
    fireEvent.click(screen.getByLabelText('Login endpoint'));
    expect(lastOAuth2()).toEqual({ oauth2_type: 'login_token' });
  });

  it('should render the login fields with JSON as the default body format', () => {
    setup({ oauth2_type: 'login_token', token_url: 'https://example.com/login' });
    expect(screen.getByPlaceholderText('Login URL')).toHaveValue('https://example.com/login');
    expect(screen.getByLabelText('JSON')).toBeChecked();
    expect(screen.getByLabelText('Form')).not.toBeChecked();
  });

  it('should keep the other settings when a field changes', () => {
    const { lastOAuth2 } = setup({ oauth2_type: 'login_token', client_id: 'my-id' });
    fireEvent.change(screen.getByPlaceholderText('(optional) data.token'), { target: { value: 'data.token' } });
    expect(lastOAuth2()).toEqual({ oauth2_type: 'login_token', client_id: 'my-id', loginTokenPath: 'data.token' });
  });

  it('should store the token lifetime as a number and unset it when cleared', () => {
    const { lastOAuth2 } = setup({ oauth2_type: 'login_token', loginTokenTtlSeconds: 60 });
    const input = screen.getByPlaceholderText('3600');
    fireEvent.change(input, { target: { value: '82800' } });
    expect(lastOAuth2().loginTokenTtlSeconds).toBe(82800);
    fireEvent.change(input, { target: { value: '' } });
    expect(lastOAuth2().loginTokenTtlSeconds).toBeUndefined();
  });
});
