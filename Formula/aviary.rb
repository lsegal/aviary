# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.318'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.318/aviary_v1.0.318_darwin_arm64.tar.gz'
      sha256 '23de6ffe6265c76bee009416c6a2625c30171689e972ab5cbfecbcf6c0817dda'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.318/aviary_v1.0.318_darwin_amd64.tar.gz'
      sha256 'c1a3128748e029f9f4725ad496bc39c422f9c3702a1302b7f5a4400cb0c2ef7a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.318/aviary_v1.0.318_linux_arm64.tar.gz'
      sha256 'd0193024e353ff7917b533c73ebcd2dacbdcec0e702058f0748ef26f80c7ea3b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.318/aviary_v1.0.318_linux_amd64.tar.gz'
      sha256 'd697e7f080a181c27d15f21d9156a1688b4c969e561eedf469302b50b8633969'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
