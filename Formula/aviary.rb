# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.130'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.130/aviary_v1.0.130_darwin_arm64.tar.gz'
      sha256 'fa93211510537a24c8028135aa190f8614fb962e9fc3e89ad398dc6f863a9425'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.130/aviary_v1.0.130_darwin_amd64.tar.gz'
      sha256 'f109bd3a2c098dc2c83489da520c0bd630448ca3bc6960e4adb955d49e2c1ef0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.130/aviary_v1.0.130_linux_arm64.tar.gz'
      sha256 '495c306c47d0a13e7ec6a7a425befd0bf810cdc71229898f461c440306ec119c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.130/aviary_v1.0.130_linux_amd64.tar.gz'
      sha256 'f549ade4a679b77e53dd3732cbcb0a0a4948b95289b1d6ab4d9df03e271a20a0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
