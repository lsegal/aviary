# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.280'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.280/aviary_v1.0.280_darwin_arm64.tar.gz'
      sha256 '86bc225c04a0926c5de01cf35bdb648a4eb238dc48d5093d504bc3467237abbb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.280/aviary_v1.0.280_darwin_amd64.tar.gz'
      sha256 '75c7baa0f4eb8d2e15b01cff7529c60004b6b63c17ae939ed9981bdb198f211e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.280/aviary_v1.0.280_linux_arm64.tar.gz'
      sha256 '8507e3536066b3421821da3db7f66691f7aa88611abed62cbeb5b1b513030578'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.280/aviary_v1.0.280_linux_amd64.tar.gz'
      sha256 '395c1a20dc1bf5a0f2c7c41139bf6069c90159ae0408092a32f4063b8c0ae49f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
