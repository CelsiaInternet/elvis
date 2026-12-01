package jdb

import (
	"github.com/celsiainternet/elvis/strs"
)

/**
* Drop database component
**/

// Drop database
func DropDatabase(db *DB, name string) error {
	name = strs.Lowcase(name)
	if err := validIdentifiers(name); err != nil {
		return err
	}
	sql := strs.Format(`DROP DATABASE %s;`, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop schema
func DropSchema(db *DB, name string) error {
	name = strs.Lowcase(name)
	if err := validIdentifiers(name); err != nil {
		return err
	}
	sql := strs.Format(`DROP SCHEMA %s CASCADE;`, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop table
func DropTable(db *DB, schema, name string) error {
	if err := validIdentifiers(schema, name); err != nil {
		return err
	}
	sql := strs.Format(`DROP TABLE %s.%s CASCADE;`, schema, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop column
func DropColumn(db *DB, schema, table, name string) error {
	if err := validIdentifiers(schema, table, name); err != nil {
		return err
	}
	sql := strs.Format(`ALTER TABLE %s.%s DROP COLUMN %s;`, schema, table, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop index
func DropIndex(db *DB, schema, table, field string) error {
	if err := validIdentifiers(schema, table, field); err != nil {
		return err
	}
	indexName := strs.Format(`%s_%s_IDX`, strs.Uppcase(table), strs.Uppcase(field))
	sql := strs.Format(`DROP INDEX %s.%s CASCADE;`, schema, indexName)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop trigger
func DropTrigger(db *DB, schema, table, name string) error {
	if err := validIdentifiers(schema, table, name); err != nil {
		return err
	}
	sql := strs.Format(`DROP TRIGGER %s.%s CASCADE;`, schema, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop serie
func DropSerie(db *DB, schema, name string) error {
	if err := validIdentifiers(schema, name); err != nil {
		return err
	}
	sql := strs.Format(`DROP SEQUENCE %s.%s CASCADE;`, schema, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}

// Drop user
func DropUser(db *DB, name string) error {
	name = strs.Uppcase(name)
	if err := validIdentifiers(name); err != nil {
		return err
	}
	sql := strs.Format(`DROP USER %s;`, name)

	err := db.Ddl(sql)
	if err != nil {
		return err
	}

	return nil
}
