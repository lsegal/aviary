# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.44'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.44/aviary_v1.0.44_darwin_arm64.tar.gz'
      sha256 '9d7e65d184532e079be1a91556256ab0b14b58334c6a09beba3f11c3a2f75227'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.44/aviary_v1.0.44_darwin_amd64.tar.gz'
      sha256 '33c8c9b3c56de884ffe5db21770d6f169943607cc170ee08bdcb730ee746765a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.44/aviary_v1.0.44_linux_arm64.tar.gz'
      sha256 '0ab4ca4ddebf5f73cd41e74b03118b14ed9189553e7d547a4472092045007167'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.44/aviary_v1.0.44_linux_amd64.tar.gz'
      sha256 '1f73cf238e557bd32523b4288a5ae231ea3ce1c2cf9224cb8bc98346a43b3746'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
