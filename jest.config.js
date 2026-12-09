// force timezone to UTC to allow tests to work regardless of local timezone
// generally used by snapshots, but can affect specific tests
process.env.TZ = 'UTC';
const originalConfig = require('./.config/jest.config');

module.exports = {
  // Jest configuration provided by Grafana scaffolding
  ...originalConfig,
  // d3-color 3.1.1 ships only .mjs. The scaffolded transform matches
  // .js/.ts, so Jest tries to load that file as CommonJS when Node cannot require() ESM.
  transform: {
    ...originalConfig.transform,
    '^.+\\.mjs$': originalConfig.transform['^.+\\.(t|j)sx?$'],
  },
  transformIgnorePatterns: originalConfig.transformIgnorePatterns.map((pattern) => (pattern.startsWith('node_modules') ? `../../${pattern}` : pattern)),
  moduleNameMapper: {
    ...originalConfig.moduleNameMapper,
    // uql@0.0.24 imports csv-parse/lib/sync (v4); csv-parse@7 removed that path.
    '^csv-parse/lib/sync$': '<rootDir>/src/shims/csv-parse-lib-sync.js',
    '^@/components/(.*)': '<rootDir>/src/components/$1',
    '^@/editors/(.*)': '<rootDir>/src/editors/$1',
    '^@/utils/(.*)': '<rootDir>/src/utils/$1',
    '^@/app/(.*)': '<rootDir>/src/app/$1',
    '^@/types/(.*)': '<rootDir>/src/types/$1',
    '^@/constants': '<rootDir>/src/constants.ts',
    '^@/datasource': '<rootDir>/src/datasource.ts',
    '^@/interpolate': '<rootDir>/src/interpolate.ts',
    '^@/migrate': '<rootDir>/src/migrate.ts',
    '^@/selectors': '<rootDir>/src/selectors.ts',
  },
};
