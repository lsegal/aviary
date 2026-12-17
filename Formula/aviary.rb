# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.204'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.204/aviary_v1.0.204_darwin_arm64.tar.gz'
      sha256 '8605a37a36da2b26409bec5c033d9e9424af58ebdff91e0f8ab4cb7d463a5da2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.204/aviary_v1.0.204_darwin_amd64.tar.gz'
      sha256 '8139bc4fb53e7c07a9e55ee3ed806621d6a4407b6a434f0d5da9d358dbb969e1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.204/aviary_v1.0.204_linux_arm64.tar.gz'
      sha256 '177eb97ac89ddbc7079ba22cd6bc67814d8ec632dc90b9a1a020929fadbb0cb4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.204/aviary_v1.0.204_linux_amd64.tar.gz'
      sha256 'f3a69e9466ca1a1737992bcbd43a2cf0bb767776a565d3147d5d7fc0274f6e1d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
