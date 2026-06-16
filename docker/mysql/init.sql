-- Day 2 will add DDL migrations. This script ensures charset for the default database.
CREATE DATABASE IF NOT EXISTS ark_gateway
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;
