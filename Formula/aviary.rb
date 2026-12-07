# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.101'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.101/aviary_v1.0.101_darwin_arm64.tar.gz'
      sha256 '49e4494bd8b2f4dda1249a188e4e6ee51d53a33fe432eab4f47e23cf9d561353'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.101/aviary_v1.0.101_darwin_amd64.tar.gz'
      sha256 '8a06a0a68f8c2863b4fd98f84829a688c530b5f87c1921dd751709da922613a3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.101/aviary_v1.0.101_linux_arm64.tar.gz'
      sha256 '7b2faa912617b733ca2b6663927c8c1532416aa155bb997a009d57c6c62b6e5f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.101/aviary_v1.0.101_linux_amd64.tar.gz'
      sha256 '06f8e8dd0a37e62c5ffcf8c0ef68c3c18effc4e9f02e18e596d454f3dc678335'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
