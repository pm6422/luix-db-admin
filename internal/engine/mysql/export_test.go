package mysql

import (
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/enginetest"
	"github.com/pm6422/luix-db-admin/internal/export"
)

const difficult = "SET NAMES utf8mb4; SET sql_mode = ''; SET time_zone = '+03:00';\n" + `
CREATE TABLE a_first (id int AUTO_INCREMENT PRIMARY KEY, later int, f float, d double, g point SRID 4326, n geometry, t timestamp NULL, b bit(3),
  twice int AS (later * 2) VIRTUAL, s varchar(50) CHARACTER SET latin1, bin varbinary(5), zero int zerofill) AUTO_INCREMENT = 50;
CREATE TABLE z_later (id int PRIMARY KEY, first int, FOREIGN KEY (first) REFERENCES a_first (id));
ALTER TABLE a_first ADD FOREIGN KEY (later) REFERENCES z_later (id);
INSERT INTO z_later VALUES (0, NULL), (7, NULL);
INSERT INTO a_first (id, later, f, d, g, n, t, b, s, bin, zero) VALUES
  (1, 7, 16777216, 1.7976931348623157e308, ST_GeomFromText('POINT(10 20)', 4326), ST_GeomFromText('LINESTRING(0 0, 1 1)'), '2026-07-01 12:00:00', b'101', 'caf\u00e9 \\ '' " \n', x'', 5),
  (2, NULL, 0.1, 0.1, ST_GeomFromText('POINT(1 2)', 4326), NULL, NULL, NULL, '', x'00FF27', NULL);
UPDATE z_later SET first = 1 WHERE id = 7;
CREATE TABLE long_rows (v text);
INSERT INTO long_rows WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 900) SELECT concat(repeat('long ', 100), i) FROM n;
CREATE VIEW b_view AS SELECT 1 AS one;
CREATE VIEW a_view AS SELECT one FROM b_view;
CREATE TABLE log (v text);
DELIMITER ;;
CREATE FUNCTION twice(n int) RETURNS int DETERMINISTIC BEGIN DECLARE x int; SET x = n * 2; RETURN x; END;;
CREATE PROCEDURE ` + "`a proc`" + `() BEGIN SELECT 1; SELECT ';;'; END;;
SET sql_mode = 'ANSI_QUOTES';;
CREATE TRIGGER logged AFTER INSERT ON z_later FOR EACH ROW BEGIN INSERT INTO "log" VALUES (NEW.id); END;;
CREATE EVENT daily ON SCHEDULE EVERY 1 DAY STARTS '2030-01-01 00:00:00' DO BEGIN DELETE FROM log; END;;
DELIMITER ;
SET sql_mode = '';
CREATE OR REPLACE VIEW b_view AS SELECT twice(id) AS one FROM a_first;
`

func testExport(t *testing.T, c testcontainers.Container, target engine.Target, e *database) {
	const client = `MYSQL_PWD='p@ss' mysql --default-character-set=utf8mb4 -uroot `
	source := strings.NewReplacer(`\u00e9`, "é").Replace(difficult)
	enginetest.Client(t, c, source, client+"'app db'")
	enginetest.Client(t, c, "CREATE DATABASE `copy`", client)
	script := enginetest.Dump(t, e, engine.MySQL, "app db", "", export.Script{Structure: true, Data: true})
	enginetest.Client(t, c, script, client+"copy")
	again := enginetest.Dump(t, e, engine.MySQL, "copy", "", export.Script{Structure: true, Data: true})
	if a, b := strings.Split(script, "\n"), strings.Split(strings.ReplaceAll(again, "`copy`.", "`app db`."), "\n"); strings.Join(a, "\n") != strings.Join(b, "\n") {
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Errorf("the copy differs in line %d:\n%.300s\n%.300s", i+1, a[i], b[i])
				break
			}
		}
		t.Errorf("%d and %d lines", len(a), len(b))
	}
	for _, want := range []string{"CREATE TRIGGER", "CREATE EVENT", "CREATE FUNCTION", "CREATE PROCEDURE", "DELIMITER ;;", "16777216", "AUTO_INCREMENT=50"} {
		if !strings.Contains(script, want) {
			t.Errorf("%s is missing", want)
		}
	}
	for _, unwanted := range []string{"DEFINER=", "`app db`."} {
		if i := strings.Index(script, unwanted); i >= 0 {
			t.Errorf("%s is in the script: %.200s", unwanted, script[max(0, i-100):])
		}
	}
	// Compared by the server, because both exports could lose the same.
	s := enginetest.Session(t, e, "copy", 5)
	result := enginetest.Script(t, s, engine.MySQL, "SELECT count(*) FROM a_first a JOIN `app db`.a_first b ON a.id = b.id AND a.f <=> b.f AND a.d <=> b.d AND a.t <=> b.t AND a.b <=> b.b "+
		"AND BINARY a.s <=> BINARY b.s AND a.bin <=> b.bin AND a.zero <=> b.zero AND a.g <=> b.g AND a.n <=> b.n AND ST_SRID(a.g) = 4326; SELECT count(*) FROM long_rows")
	enginetest.Equal(t, "rows", result.Sets[0].Rows[0][0].Text, "900")
	enginetest.Equal(t, "equal rows", enginetest.Script(t, s, engine.MySQL, "SELECT count(*) FROM a_first a JOIN `app db`.a_first b ON a.id = b.id AND a.f <=> b.f AND a.d <=> b.d "+
		"AND a.t <=> b.t AND a.b <=> b.b AND BINARY a.s <=> BINARY b.s AND a.bin <=> b.bin AND a.zero <=> b.zero AND a.g <=> b.g AND a.n <=> b.n AND ST_SRID(a.g) = 4326").Sets[0].Rows[0][0].Text, "2")
	enginetest.Equal(t, "triggers did not run", enginetest.Script(t, s, engine.MySQL, "SELECT count(*) FROM log").Sets[0].Rows[0][0].Text, "0")

	enginetest.Exports(t, e, engine.MySQL, "app db")
	locked := target
	locked.ReadOnly = true
	enginetest.Streams(t, open(t, locked), "app db", "TRUNCATE items", "SET @x = 1")
}
