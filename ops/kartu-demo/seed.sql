BEGIN;
INSERT INTO accounts(id,customer_name) VALUES(101,'Demo Buku Kartu');
INSERT INTO google_identities(subject,account_id,linked_at) VALUES('sample-admin',101,unixepoch());
INSERT INTO exclusive_admin_access(email,subject,account_id) VALUES('owner@example.test','sample-admin',101);
UPDATE online_stock SET kg=1000000;

INSERT INTO buku_cash_closes(day,opening,counted,source,staff_id)
VALUES('2026-12-08',200000,435000,'DEMO-KAS-01',101);
INSERT INTO buku_cash_movements(reference,day,kind,amount,source,staff_id) VALUES
('DEMO-SALE-01','2026-12-08','sale',320000,'Arsip demo / penjualan tunai',101),
('DEMO-OIL-01','2026-12-08','out',80000,'Arsip demo / nota minyak DEMO-OIL-01',101);

INSERT INTO buku_documents(id,day,reference,source,amount,origin,origin_reference,origin_source,submitted_by)
SELECT 1,day,reference,source,amount,'cash',reference,source,staff_id
FROM buku_cash_movements WHERE reference='DEMO-OIL-01';
INSERT INTO buku_journals(id,document_id,day,note,actor_id)
VALUES(1,1,'2026-12-08','Nota demo cocok dengan pengeluaran tunai DEMO-OIL-01',101);
INSERT INTO buku_journal_lines(journal_id,line,account,side,amount)
VALUES(1,1,'raw_oil','D',80000),(1,2,'cash','K',80000);

INSERT INTO buku_batches(reference,day,name,ingredients,oil,packaging,labour,other,saleable_grams,source,staff_id)
VALUES('DEMO-BATCH-01','2026-12-08','Kerupuk Atom Narita',200000,40000,20000,60000,0,8000,
       'Kartu produksi demo / pemakaian setengah minyak DEMO-OIL-01',101);

INSERT INTO buku_documents(id,day,reference,source,amount,origin,origin_reference,origin_source,submitted_by)
SELECT 2,day,'DEMO-BATCH-01-OIL',source,oil,'document','','',staff_id
FROM buku_batches WHERE reference='DEMO-BATCH-01';
INSERT INTO buku_journals(id,document_id,day,note,actor_id)
VALUES(2,2,'2026-12-08','Pemakaian minyak DEMO-OIL-01 untuk DEMO-BATCH-01',101);
INSERT INTO buku_journal_lines(journal_id,line,account,side,amount)
VALUES(2,1,'finished_goods','D',40000),(2,2,'raw_oil','K',40000);
COMMIT;
