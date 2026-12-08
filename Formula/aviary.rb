# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.124'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.124/aviary_v1.0.124_darwin_arm64.tar.gz'
      sha256 '0a2dafad38d83df40d44302f7cab3b9a71d3b80193e44455861f17eb04fd81d1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.124/aviary_v1.0.124_darwin_amd64.tar.gz'
      sha256 '0c4ca0143380f40837965701c7d7594b1ca7a5a7033be47c2fcaaeb6bb68beeb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.124/aviary_v1.0.124_linux_arm64.tar.gz'
      sha256 'd3d1a2e3d8d722a7ee9146d490cde9367f4726ce2d490517ad052d33f61f83df'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.124/aviary_v1.0.124_linux_amd64.tar.gz'
      sha256 'c416c7481b6775b310c8a33adabf6160dbcc95d317e0eb4bb785d6e467596e9a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
