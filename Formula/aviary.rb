# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.183'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.183/aviary_v1.0.183_darwin_arm64.tar.gz'
      sha256 '5a2764e46fe02e6a5fcd993d43aceeaf61a989139ccd27f20a0261e353ec8102'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.183/aviary_v1.0.183_darwin_amd64.tar.gz'
      sha256 '35e6c81c9caa1f22160b20ecd6b3b0636e6f4796e2bcd658c033af1d04417111'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.183/aviary_v1.0.183_linux_arm64.tar.gz'
      sha256 '0d7e2218d99d24d1b6d8a5c6d803067a370be962b3992a6dc0bfffc5fe884ac2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.183/aviary_v1.0.183_linux_amd64.tar.gz'
      sha256 'c4d7f498ff835f59496a8363bf2eff12654587ac872566602a601634a6a6146a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
