# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.262'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.262/aviary_v1.0.262_darwin_arm64.tar.gz'
      sha256 'cfc4807fc8564b3bd8152a8a06459c93fddd4c61f72eab4b4a522f1cb45283a8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.262/aviary_v1.0.262_darwin_amd64.tar.gz'
      sha256 'ad3d81d803ba50003578135b6ed98e5d9311c1eae2abe8fb6425c906f40de1cf'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.262/aviary_v1.0.262_linux_arm64.tar.gz'
      sha256 '0024b4202e1e64dde20d8967c03c7106b7f4c7fbabf8a6ccb90f283c3b9afbb7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.262/aviary_v1.0.262_linux_amd64.tar.gz'
      sha256 '8469485919b6ab6775ffd0c6f5978a6618f9c21e22545291530be12f5c90a530'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
