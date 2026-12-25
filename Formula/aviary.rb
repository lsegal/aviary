# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.315'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.315/aviary_v1.0.315_darwin_arm64.tar.gz'
      sha256 '433fe5bdf408eab28e15256d65ad2d177303de5abf3988e2d874d66cb1df1f46'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.315/aviary_v1.0.315_darwin_amd64.tar.gz'
      sha256 '0b07b872e00840ba0ef4b354313a241ac552b1e00ca73986aa9d560846dde584'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.315/aviary_v1.0.315_linux_arm64.tar.gz'
      sha256 '378464f6f374729a81d9d4c8faf9064373d12172f62256d775d6d9f575a0c42c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.315/aviary_v1.0.315_linux_amd64.tar.gz'
      sha256 '086ae1d46222af0dc46b53e77eea3975e0b52a0bbf76d236eedc8a9a50b9071b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
