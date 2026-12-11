import {
  AppShell as MantineAppShell,
  Avatar,
  Group,
  Menu,
  NavLink,
  Text,
  Tooltip,
  UnstyledButton,
  type AppShellProps,
} from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import {
  IconCalendar,
  IconChevronDown,
  IconLayoutBoard,
  IconLogout,
  IconUser,
  IconUsers,
  type Icon,
} from '@tabler/icons-react';
import { Suspense } from 'react';
import { NavLink as RouterNavLink, Outlet, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';

import { PageSkeleton } from '@/app/PageSkeleton';
import { useLogout, useSession } from '@/shared/api/queries';
import { Block, Loading } from '@/shared/components/Skeletons';
import { initials } from '@/shared/lib/name';
import { leaveFor } from '@/shared/lib/navigation';

import classes from './AppShell.module.css';

/* The header and the bar of tabs are as high as each other, plus the strip a
   standalone iPhone keeps free above and below its content. */
const BAR = '3.5rem';
const HEADER_HEIGHT = `calc(${BAR} + env(safe-area-inset-top))`;
const TABS_HEIGHT = `calc(${BAR} + env(safe-area-inset-bottom))`;

/** Where the ways around are: at the bottom of a phone, a narrow bar of icons on a tablet, the full bar on a computer. */
type Placement = 'tabs' | 'rail' | 'bar';

/** The frame of the width the app is seen at. Asked before the first paint, so that it is the right one from the start. */
function usePlacement(): Placement {
  const wide = useMediaQuery('(min-width: 48em)', false, { getInitialValueInEffect: false });
  const bar = useMediaQuery('(min-width: 75em)', false, { getInitialValueInEffect: false });
  return !wide ? 'tabs' : bar ? 'bar' : 'rail';
}

/** The shell of Mantine as a frame needs it: what stands where, and how high or wide. */
function layoutOf(placement: Placement): Pick<AppShellProps, 'header' | 'navbar' | 'footer' | 'padding'> {
  return {
    header: { height: HEADER_HEIGHT },
    navbar: placement === 'tabs' ? undefined : { width: placement === 'bar' ? 240 : 72, breakpoint: 'sm', collapsed: { mobile: true } },
    footer: placement === 'tabs' ? { height: TABS_HEIGHT } : undefined,
    padding: { base: 'sm', sm: 'md' },
  };
}

type Entry = {
  to: string;
  icon: Icon;
  label: string;
};

/** Frame of the signed-in area: header, navigation and the current page. */
export function AppShell() {
  const { t } = useTranslation();
  const { user } = useSession();
  const placement = usePlacement();

  return (
    <MantineAppShell {...layoutOf(placement)}>
      <MantineAppShell.Header className="safe-top safe-x">
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Text fw={600} size="lg" className={classes.brand}>
            {t('app.name')}
          </Text>
          {user && <AccountMenu name={user.display_name || user.username} isAdmin={user.is_admin} />}
        </Group>
      </MantineAppShell.Header>

      {placement !== 'tabs' && (
        <MantineAppShell.Navbar className="safe-x">
          <MantineAppShell.Section grow p="sm">
            <Navigation placement={placement} />
          </MantineAppShell.Section>
        </MantineAppShell.Navbar>
      )}

      <MantineAppShell.Main>
        {/* A page that comes in a piece of its own is awaited here, inside its frame. */}
        <Suspense fallback={<PageSkeleton />}>
          <Outlet />
        </Suspense>
      </MantineAppShell.Main>

      {placement === 'tabs' && (
        <MantineAppShell.Footer className={`safe-bottom ${classes.tabs}`}>
          <Navigation placement="tabs" />
        </MantineAppShell.Footer>
      )}
    </MantineAppShell>
  );
}

/** How wide the names of the ways around are, in a bar that has room for them. */
const WAY_WIDTHS = [38, 71, 60];

/**
 * The frame while the session is on its way. Its bars stand where they will,
 * with the shapes of what fills them: the name of the app, the one who is
 * signed in, and the ways around, three of them as anybody has. The page the
 * address names is already in its place. It is shapes and not the ways
 * themselves: who asks is not known yet, and somebody who is not signed in
 * should not see the app open and close again.
 */
export function FrameSkeleton() {
  const placement = usePlacement();
  return (
    <Loading>
      <MantineAppShell {...layoutOf(placement)}>
        <MantineAppShell.Header className="safe-top safe-x">
          <Group h="100%" px="md" justify="space-between" wrap="nowrap">
            <Block h={22} w={56} />
            <Group gap="xs" wrap="nowrap">
              <Block circle w={28} h={28} />
              <Block h={12} w={52} visibleFrom="sm" />
            </Group>
          </Group>
        </MantineAppShell.Header>

        {placement !== 'tabs' && (
          <MantineAppShell.Navbar className="safe-x">
            <MantineAppShell.Section grow p="sm">
              {WAY_WIDTHS.map((width, way) => (
                <WaySkeleton key={way} placement={placement} width={width} />
              ))}
            </MantineAppShell.Section>
          </MantineAppShell.Navbar>
        )}

        <MantineAppShell.Main>
          <PageSkeleton />
        </MantineAppShell.Main>

        {placement === 'tabs' && (
          <MantineAppShell.Footer className={`safe-bottom ${classes.tabs}`}>
            {WAY_WIDTHS.map((width, way) => (
              <WaySkeleton key={way} placement="tabs" width={width} />
            ))}
          </MantineAppShell.Footer>
        )}
      </MantineAppShell>
    </Loading>
  );
}

type WayProps = {
  placement: Placement;
  width: number;
};

/**
 * One of the ways around while nobody is signed in: where its sign is, and
 * its name where there is room for one. It takes the place and the height of
 * the way it stands for, so that nothing moves when the ways arrive.
 */
function WaySkeleton({ placement, width }: WayProps) {
  if (placement === 'tabs') {
    return (
      <div className={classes.tab}>
        <Block w={20} h={20} radius="sm" />
        <Block h={8} w={40} />
      </div>
    );
  }
  return (
    <Group className={placement === 'rail' ? classes.railItem : classes.way} gap={12} wrap="nowrap">
      <Block w={20} h={20} m={2} radius="sm" />
      {placement === 'bar' && <Block h={12} w={width} />}
    </Group>
  );
}

/** The ways around, each in the shape its place needs. */
function Navigation({ placement }: { placement: Placement }) {
  const { t } = useTranslation();
  const { user } = useSession();
  const entries: Entry[] = [
    { to: '/', icon: IconLayoutBoard, label: t('nav.boards') },
    { to: '/calendar', icon: IconCalendar, label: t('nav.calendar') },
    { to: '/profile', icon: IconUser, label: t('nav.profile') },
  ];
  if (user?.is_admin) entries.push({ to: '/admin/users', icon: IconUsers, label: t('nav.users') });

  return entries.map((entry) => <NavEntry key={entry.to} entry={entry} placement={placement} />);
}

type NavEntryProps = {
  entry: Entry;
  placement: Placement;
};

/** One way around. "/" is active only for itself, the rest also for their sub-pages. */
function NavEntry({ entry, placement }: NavEntryProps) {
  const { pathname } = useLocation();
  const active = entry.to === '/' ? pathname === '/' : pathname === entry.to || pathname.startsWith(`${entry.to}/`);
  const icon = <entry.icon stroke={1.6} />;
  const current = active ? 'page' : undefined;

  if (placement === 'tabs') {
    return (
      <RouterNavLink to={entry.to} className={`${classes.tab} ${active ? classes.tabActive : ''}`} aria-current={current}>
        {icon}
        <span className={classes.tabLabel}>{entry.label}</span>
      </RouterNavLink>
    );
  }
  // The narrow bar has no room for words: the name is told to whoever needs it said.
  if (placement === 'rail') {
    return (
      <Tooltip label={entry.label} position="right" withArrow>
        <NavLink
          component={RouterNavLink}
          to={entry.to}
          aria-label={entry.label}
          aria-current={current}
          leftSection={icon}
          active={active}
          variant="subtle"
          className={classes.railItem}
          style={{ justifyContent: 'center', paddingInline: 0 }}
        />
      </Tooltip>
    );
  }
  return (
    <NavLink
      component={RouterNavLink}
      to={entry.to}
      label={entry.label}
      leftSection={icon}
      active={active}
      aria-current={current}
      variant="subtle"
      mb={4}
    />
  );
}

type AccountMenuProps = {
  name: string;
  isAdmin: boolean;
};

/** The signed-in user at the right of the header: profile, users, sign out. */
function AccountMenu({ name, isAdmin }: AccountMenuProps) {
  const { t } = useTranslation();
  const logout = useLogout();
  const navigate = useNavigate();

  // Signing out loads the login page afresh even when the request failed: the
  // next page load shows whether the session is still alive, nothing of the user
  // who left stays in memory, and the next person starts from the boards.
  const onLogout = async () => {
    try {
      await logout.mutateAsync();
    } catch {
      // Left for the next page load to sort out.
    }
    leaveFor('/login');
  };

  return (
    <Menu position="bottom-end" withinPortal>
      <Menu.Target>
        <UnstyledButton className={classes.account} aria-label={t('nav.accountMenu')}>
          <Group gap="xs" wrap="nowrap">
            <Avatar size="sm" color="blue">
              {initials(name)}
            </Avatar>
            <Text size="sm" visibleFrom="sm">
              {name}
            </Text>
            <IconChevronDown size={14} />
          </Group>
        </UnstyledButton>
      </Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>
          {name}
          {isAdmin ? ` · ${t('shell.roleAdmin')}` : ''}
        </Menu.Label>
        <Menu.Item leftSection={<IconUser stroke={1.8} size={16} />} onClick={() => navigate('/profile')}>
          {t('nav.profile')}
        </Menu.Item>
        {isAdmin && (
          <Menu.Item leftSection={<IconUsers stroke={1.8} size={16} />} onClick={() => navigate('/admin/users')}>
            {t('nav.users')}
          </Menu.Item>
        )}
        <Menu.Divider />
        <Menu.Item leftSection={<IconLogout stroke={1.8} size={16} />} onClick={() => void onLogout()}>
          {t('nav.logout')}
        </Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}
