#!/bin/bash
# Facts about detaching a partition that a foreign key refers to.
P="psql -X -At -F | -v ON_ERROR_STOP=0"
$P -c "select split_part(version(), ' ', 2)"
$P 2>&1 <<'S'
create table orders(id bigint primary key, total numeric) partition by range(id);
create table o1 partition of orders for values from (0) to (1000000);
create table o2 partition of orders for values from (1000000) to (2000000);
create table o3 partition of orders for values from (2000000) to (3000000);
insert into orders select g, 1 from generate_series(0, 2999999, 3) g;
create table lines(order_id bigint references orders, n int);
insert into lines select 1000002 + 3 * (g % 300000), g from generate_series(1, 4000000) g;
analyze;
S
echo "== nobody refers to o1"
$P -c '\timing on' -c 'alter table orders detach partition o1 concurrently' 2>&1
echo "== a writer of lines waits, beside another detach (o3)"
( for i in $(seq 1 60); do s=$(date +%s%N); $P -c "set lock_timeout='20s'" -c "insert into lines values (1000002, $i)" >/dev/null 2>&1; e=$(( ($(date +%s%N)-s)/1000000 )); [ $e -gt 100 ] && echo "a writer of lines took $e ms"; sleep 0.02; done ) &
W=$!; sleep 0.4
$P -c '\timing on' -c 'alter table orders detach partition o3 concurrently' 2>&1; wait $W
echo "== with an index on the foreign key"
$P -c 'create index on lines (order_id)' -c 'create table o5 partition of orders for values from (4000000) to (5000000)' -c 'insert into orders select g, 1 from generate_series(4000000, 4999999, 3) g' -c 'analyze'
$P -c '\timing on' -c 'alter table orders detach partition o5 concurrently' 2>&1
echo "== rows refer to o2"
$P -c 'alter table orders detach partition o2 concurrently' 2>&1
echo "== a long writer of lines, and then o4"
$P -c 'create table o4 partition of orders for values from (3000000) to (4000000)' 
( echo "begin; insert into lines values (1000002, 0);"; sleep 4; echo "commit;" ) | $P >/dev/null &
sleep 0.7; ( sleep 1; s=$(date +%s%N); $P -c "insert into lines values (1000002, 9)" >/dev/null 2>&1; echo "another writer of lines took $(( ($(date +%s%N)-s)/1000000 )) ms" ) &
sleep 0.2; PGOPTIONS="-c lock_timeout=10s" $P -c '\timing on' -c 'alter table orders detach partition o4 concurrently' 2>&1; wait
echo "== pending ones"; $P -c "select c.relname, inhdetachpending from pg_inherits join pg_class c on c.oid = inhrelid where inhparent = 'orders'::regclass order by 1"
echo "== not valid on a partitioned referrer"
$P 2>&1 <<'S'
create table c(id int primary key); create table p(id int, c int) partition by range(id);
alter table p add foreign key (c) references c not valid;
S
