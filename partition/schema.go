package partition

// Schema creates what the module keeps in the app's database, and the functions
// that migrations and queries call. An app copies it into a migration of its
// own, before the first table that is split; New runs no DDL but that of
// partitions. SchemaDown takes it away again.
//
//   - dated_id(at, seq) gives a row's id: the UTC day of at above the sequence's next
//     value. dated_id_floor(day) is the first id of a day, and dated_id_day(id)
//     the day of an id.
//   - partition_follow(table, column) says that column, a date or a
//     timestamptz, always falls on the day of the row's key.
//   - partition_while_open(table, name, definition) declares an index that only
//     open partitions have; definition is what create index has after the table.
//     partition_index_drop(table, name) takes it back.
//   - partition_trigger_drop(table, name) drops a trigger from a table and from its
//     partitions, which have one of their own when it runs once a statement.
//   - partition_forget(table) forgets what was declared for a table: for a down
//     migration, before it drops the table.
const Schema = `create type partition_state as enum ('open', 'closed');

create table partitions (
    name      text primary key,
    parent    text not null,
    from_day  date, -- null: from the beginning
    until_day date not null,
    state     partition_state not null default 'open',
    closed_at timestamptz,
    check (from_day < until_day),
    unique (parent, until_day)
);

create table partition_indexes (
    parent     text not null,
    name       text not null check (name ~ '^[a-z_][a-z0-9_]*$'),
    definition text not null,
    primary key (parent, name)
);

create table partition_dates (
    parent text not null,
    name   text not null,
    primary key (parent, name)
);

create function dated_id_floor(day date) returns bigint language sql immutable strict parallel safe as
$$ select (day - date '2000-01-01')::bigint << 37 $$;

create function dated_id(at timestamptz, seq regclass) returns bigint language sql volatile strict as
$$ select dated_id_floor((at at time zone 'UTC')::date) | (nextval(seq) & 137438953471) $$;

create function dated_id_day(id bigint) returns date language sql immutable strict parallel safe as
$$ select date '2000-01-01' + (id >> 37)::int $$;

create function partition_follow(tab regclass, col text) returns void language sql as
$$ insert into partition_dates (parent, name) select relname, col from pg_class where oid = tab $$;

create function partition_while_open(tab regclass, idx text, def text) returns void language plpgsql as $$
declare
    part text;
begin
    insert into partition_indexes (parent, name, definition) select relname, idx, def from pg_class where oid = tab;
    for part in select c.relname from pg_inherits i join pg_class c on c.oid = i.inhrelid
        where i.inhparent = tab and not exists (select 1 from partitions p where p.name = c.relname and p.state <> 'open')
    loop
        execute format('create index %I on %I %s', part || '_' || idx, part, def);
    end loop;
end $$;

create function partition_index_drop(tab regclass, idx text) returns void language plpgsql as $$
declare
    part text;
begin
    delete from partition_indexes i using pg_class c where c.oid = tab and i.parent = c.relname and i.name = idx;
    for part in select c.relname from pg_inherits i join pg_class c on c.oid = i.inhrelid where i.inhparent = tab loop
        execute format('drop index if exists %I', part || '_' || idx);
    end loop;
end $$;

create function partition_trigger_drop(tab regclass, trg text) returns void language plpgsql as $$
declare
    part text;
begin
    execute format('drop trigger %I on %s', trg, tab);
    for part in select c.relname from pg_inherits i join pg_class c on c.oid = i.inhrelid where i.inhparent = tab loop
        execute format('drop trigger if exists %I on %I', trg, part);
    end loop;
end $$;

create function partition_forget(tab text) returns void language sql as $$
    delete from partition_indexes where parent = tab;
    delete from partition_dates where parent = tab;
    delete from partitions where parent = tab;
$$;

create view partition_view as
    select p.name, p.parent, p.from_day, p.until_day, p.state, p.closed_at,
        greatest(c.reltuples, 0)::bigint as row_count,
        pg_total_relation_size(c.oid)::bigint as size_bytes,
        s.spcname::text as tablespace
    from partitions p
    join pg_catalog.pg_class c on c.oid = to_regclass(quote_ident(p.name))
    join pg_catalog.pg_database d on d.datname = current_database()
    join pg_catalog.pg_tablespace s on s.oid = case c.reltablespace when 0 then d.dattablespace else c.reltablespace end;

comment on view partition_view is 'Partitions';
comment on column partition_view.parent is 'Table';
comment on column partition_view.from_day is 'From';
comment on column partition_view.until_day is 'Until';
comment on column partition_view.row_count is 'Rows, about';
comment on column partition_view.size_bytes is 'Size in bytes, with indexes';
`

// SchemaDown undoes Schema, for the down migration beside it.
const SchemaDown = `drop view partition_view;
drop function partition_forget(text);
drop function partition_trigger_drop(regclass, text);
drop function partition_index_drop(regclass, text);
drop function partition_while_open(regclass, text, text);
drop function partition_follow(regclass, text);
drop function dated_id_day(bigint);
drop function dated_id(timestamptz, regclass);
drop function dated_id_floor(date);
drop table partition_dates;
drop table partition_indexes;
drop table partitions;
drop type partition_state;
`
