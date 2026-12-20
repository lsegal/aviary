# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.240'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.240/aviary_v1.0.240_darwin_arm64.tar.gz'
      sha256 'faac527c60f49e8f00850d408dc48b383a43dea2a5add858bfd50a6893cd5d9a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.240/aviary_v1.0.240_darwin_amd64.tar.gz'
      sha256 'ba2d027dafc4e38d64978bab5838c577ccb0f8eff88983c600ef6722015f9117'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.240/aviary_v1.0.240_linux_arm64.tar.gz'
      sha256 'a5feacfd84af4ebdd2ec69b66ac14a1ca995c980916910941d3ad4abd573232e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.240/aviary_v1.0.240_linux_amd64.tar.gz'
      sha256 'cbd1f2b179cb8ded8024249b2ee47ddaaba68eb25179e0b0aa7852edab56f0e8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
