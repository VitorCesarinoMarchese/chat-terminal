import type { Config } from "jest"

const config: Config = {
  testEnvironment: "node",
  testMatch: ["<rootDir>/tests/jest/**/*.test.ts"],
  setupFiles: ["<rootDir>/tests/jest/setup/env.ts"],
  globalSetup: "<rootDir>/tests/jest/setup/globalSetup.ts",
  restoreMocks: true,
  // All suites share one database.
  maxWorkers: 1,
  testTimeout: 15000,
  collectCoverageFrom: ["src/**/*.ts"],
  transform: { "^.+\\.ts$": ["ts-jest", { tsconfig: "<rootDir>/tsconfig.test.json" }] },
}

export default config
